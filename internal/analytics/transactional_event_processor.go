package analytics

import (
	"context"
	"fmt"

	"github.com/cauppo/analytics-service/internal/consumer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TransactionalEventHandler func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error

type txBeginner interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

type TransactionalEventProcessor struct {
	beginner txBeginner
	handlers map[string]TransactionalEventHandler
}

func NewTransactionalEventProcessor(pool *pgxpool.Pool, handlers map[string]TransactionalEventHandler) *TransactionalEventProcessor {
	return newTransactionalEventProcessor(pool, handlers)
}

func newTransactionalEventProcessor(beginner txBeginner, handlers map[string]TransactionalEventHandler) *TransactionalEventProcessor {
	cloned := make(map[string]TransactionalEventHandler, len(handlers))
	for routingKey, handler := range handlers {
		cloned[routingKey] = handler
	}

	return &TransactionalEventProcessor{
		beginner: beginner,
		handlers: cloned,
	}
}

func (p *TransactionalEventProcessor) Process(ctx context.Context, routingKey string, envelope consumer.RawEnvelope) error {
	if p == nil || p.beginner == nil {
		return fmt.Errorf("transactional event processor requires a database pool")
	}

	handler, ok := p.handlers[routingKey]
	if !ok || handler == nil {
		return fmt.Errorf("unsupported analytics routing key %q", routingKey)
	}

	tx, err := p.beginner.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin analytics projection transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	repository := newPgxProjectionWriteRepositoryWithExecer(tx)
	claimed, err := repository.ClaimProcessedEvent(ctx, ProcessedEventRecord{
		EventID:        envelope.EventID,
		EventType:      envelope.EventType,
		Source:         envelope.Source,
		OrganizationID: stringValue(envelope.Tenant.OrganizationID),
		RestaurantID:   stringValue(envelope.Tenant.RestaurantID),
		TraceID:        envelope.TraceID,
	})
	if err != nil {
		return fmt.Errorf("claim analytics processed event: %w", err)
	}
	if !claimed {
		return nil
	}

	if err := handler(ctx, repository, envelope); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit analytics projection transaction: %w", err)
	}

	return nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
