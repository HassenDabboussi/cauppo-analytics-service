package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cauppo/analytics-service/internal/consumer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type transactionalBeginnerSpy struct {
	tx  *transactionalTxSpy
	err error
}

func (spy *transactionalBeginnerSpy) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	if spy.err != nil {
		return nil, spy.err
	}
	return spy.tx, nil
}

type transactionalExecCall struct {
	query string
	args  []any
}

type transactionalTxSpy struct {
	pgx.Tx
	execCalls     []transactionalExecCall
	execResults   []pgconn.CommandTag
	execErrors    []error
	commitCalls   int
	rollbackCalls int
	commitErr     error
}

func (spy *transactionalTxSpy) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	spy.execCalls = append(spy.execCalls, transactionalExecCall{
		query: query,
		args:  append([]any(nil), args...),
	})

	index := len(spy.execCalls) - 1
	if index < len(spy.execErrors) && spy.execErrors[index] != nil {
		return pgconn.CommandTag{}, spy.execErrors[index]
	}
	if index < len(spy.execResults) {
		return spy.execResults[index], nil
	}

	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (spy *transactionalTxSpy) Commit(context.Context) error {
	spy.commitCalls++
	return spy.commitErr
}

func (spy *transactionalTxSpy) Rollback(context.Context) error {
	spy.rollbackCalls++
	return nil
}

func TestTransactionalEventProcessorSkipsDuplicateEvents(t *testing.T) {
	tx := &transactionalTxSpy{
		execResults: []pgconn.CommandTag{pgconn.NewCommandTag("INSERT 0 0")},
	}
	beginner := &transactionalBeginnerSpy{tx: tx}
	handlerCalls := 0
	processor := newTransactionalEventProcessor(beginner, map[string]TransactionalEventHandler{
		"order.created": func(context.Context, ProjectionWriteRepository, consumer.RawEnvelope) error {
			handlerCalls++
			return nil
		},
	})

	err := processor.Process(context.Background(), "order.created", consumer.RawEnvelope{
		EventID:    "evt-001",
		EventType:  "order.created",
		Source:     "order-service",
		OccurredAt: time.Now().UTC(),
		Tenant: consumer.Tenant{
			RestaurantID: pointerTo("rest-001"),
		},
		Payload: []byte(`{"orderId":"ord-001"}`),
	})
	if err != nil {
		t.Fatalf("Process returned error: %v", err)
	}

	if handlerCalls != 0 {
		t.Fatalf("handler calls = %d, want %d", handlerCalls, 0)
	}
	if tx.commitCalls != 0 {
		t.Fatalf("commit calls = %d, want %d", tx.commitCalls, 0)
	}
}

func TestTransactionalEventProcessorRunsHandlerAndCommitsNewEvents(t *testing.T) {
	tx := &transactionalTxSpy{
		execResults: []pgconn.CommandTag{pgconn.NewCommandTag("INSERT 0 1"), pgconn.NewCommandTag("INSERT 0 1")},
	}
	beginner := &transactionalBeginnerSpy{tx: tx}
	processor := newTransactionalEventProcessor(beginner, map[string]TransactionalEventHandler{
		"restaurant.updated": func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
			return repository.UpsertRestaurantProjection(ctx, RestaurantProjectionRecord{
				RestaurantID:   "rest-001",
				OrganizationID: "org-001",
				Name:           "North Branch",
				Timezone:       "Africa/Tunis",
				ServiceMode:    "dine_in",
				IsActive:       true,
				LastEventID:    envelope.EventID,
			})
		},
	})

	err := processor.Process(context.Background(), "restaurant.updated", consumer.RawEnvelope{
		EventID:    "evt-restaurant-001",
		EventType:  "restaurant.updated",
		Source:     "user-service",
		OccurredAt: time.Now().UTC(),
		TraceID:    "trace-restaurant-001",
		Tenant: consumer.Tenant{
			OrganizationID: pointerTo("org-001"),
			RestaurantID:   pointerTo("rest-001"),
		},
		Payload: []byte(`{"restaurantId":"rest-001"}`),
	})
	if err != nil {
		t.Fatalf("Process returned error: %v", err)
	}

	if tx.commitCalls != 1 {
		t.Fatalf("commit calls = %d, want %d", tx.commitCalls, 1)
	}
	if len(tx.execCalls) != 2 {
		t.Fatalf("exec calls = %d, want %d", len(tx.execCalls), 2)
	}
}

func TestTransactionalEventProcessorRollsBackWhenHandlerFails(t *testing.T) {
	tx := &transactionalTxSpy{
		execResults: []pgconn.CommandTag{pgconn.NewCommandTag("INSERT 0 1")},
	}
	beginner := &transactionalBeginnerSpy{tx: tx}
	expectedErr := errors.New("projection write failed")
	processor := newTransactionalEventProcessor(beginner, map[string]TransactionalEventHandler{
		"feedback.submitted": func(context.Context, ProjectionWriteRepository, consumer.RawEnvelope) error {
			return expectedErr
		},
	})

	err := processor.Process(context.Background(), "feedback.submitted", consumer.RawEnvelope{
		EventID:    "evt-feedback-001",
		EventType:  "feedback.submitted",
		Source:     "feedback-service",
		OccurredAt: time.Now().UTC(),
		Tenant: consumer.Tenant{
			RestaurantID: pointerTo("rest-001"),
		},
		Payload: []byte(`{"feedbackId":"fb-001"}`),
	})
	if !errors.Is(err, expectedErr) {
		t.Fatalf("Process error = %v, want %v", err, expectedErr)
	}

	if tx.commitCalls != 0 {
		t.Fatalf("commit calls = %d, want %d", tx.commitCalls, 0)
	}
	if tx.rollbackCalls == 0 {
		t.Fatal("rollback was not called after handler failure")
	}
}

func TestTransactionalEventProcessorRejectsUnsupportedRoutingKeys(t *testing.T) {
	tx := &transactionalTxSpy{}
	beginner := &transactionalBeginnerSpy{tx: tx}
	processor := newTransactionalEventProcessor(beginner, map[string]TransactionalEventHandler{})

	err := processor.Process(context.Background(), "unknown.event", consumer.RawEnvelope{
		EventID:    "evt-unknown-001",
		EventType:  "unknown.event",
		Source:     "unknown-service",
		OccurredAt: time.Now().UTC(),
		Tenant: consumer.Tenant{
			RestaurantID: pointerTo("rest-001"),
		},
		Payload: []byte(`{"id":"001"}`),
	})
	if err == nil {
		t.Fatal("Process returned nil error for unsupported routing key")
	}
}

func pointerTo(value string) *string {
	return &value
}
