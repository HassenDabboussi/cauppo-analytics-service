package analytics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type projectionWriteExecCall struct {
	query string
	args  []any
}

type projectionWriteExecSpy struct {
	calls []projectionWriteExecCall
	err   error
	tag   pgconn.CommandTag
}

func (spy *projectionWriteExecSpy) Exec(_ context.Context, query string, arguments ...any) (pgconn.CommandTag, error) {
	spy.calls = append(spy.calls, projectionWriteExecCall{
		query: query,
		args:  append([]any(nil), arguments...),
	})
	return spy.tag, spy.err
}

func TestPgxProjectionWriteRepository_RecordProcessedEvent(t *testing.T) {
	spy := &projectionWriteExecSpy{tag: pgconn.NewCommandTag("INSERT 0 1")}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)

	err := repository.RecordProcessedEvent(context.Background(), ProcessedEventRecord{
		EventID:        "event-001",
		EventType:      "restaurant.updated",
		Source:         "user-service",
		OrganizationID: "org-001",
		RestaurantID:   "rest-001",
		TraceID:        "trace-001",
	})
	if err != nil {
		t.Fatalf("RecordProcessedEvent returned error: %v", err)
	}

	if len(spy.calls) != 1 {
		t.Fatalf("expected one Exec call, got %d", len(spy.calls))
	}

	call := spy.calls[0]
	if !strings.Contains(call.query, "analytics_events_processed") {
		t.Fatalf("expected analytics_events_processed query, got %q", call.query)
	}
	if len(call.args) != 6 || call.args[0] != "event-001" {
		t.Fatalf("unexpected args: %#v", call.args)
	}
}

func TestPgxProjectionWriteRepository_ClaimProcessedEventReportsDuplicates(t *testing.T) {
	spy := &projectionWriteExecSpy{tag: pgconn.NewCommandTag("INSERT 0 0")}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)

	claimed, err := repository.ClaimProcessedEvent(context.Background(), ProcessedEventRecord{
		EventID:      "event-duplicate-001",
		EventType:    "order.created",
		Source:       "order-service",
		RestaurantID: "rest-001",
	})
	if err != nil {
		t.Fatalf("ClaimProcessedEvent returned error: %v", err)
	}

	if claimed {
		t.Fatal("ClaimProcessedEvent reported claimed=true, want false for duplicate row")
	}
}

func TestPgxProjectionWriteRepository_UpsertRestaurantProjection(t *testing.T) {
	spy := &projectionWriteExecSpy{}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)

	err := repository.UpsertRestaurantProjection(context.Background(), RestaurantProjectionRecord{
		RestaurantID:   "rest-001",
		OrganizationID: "org-001",
		Name:           "Olive Terrace",
		Timezone:       "Africa/Tunis",
		ServiceMode:    "WAITER",
		IsActive:       true,
		LastEventID:    "event-restaurant-001",
	})
	if err != nil {
		t.Fatalf("UpsertRestaurantProjection returned error: %v", err)
	}

	if len(spy.calls) != 1 {
		t.Fatalf("expected one Exec call, got %d", len(spy.calls))
	}

	call := spy.calls[0]
	if !strings.Contains(call.query, "analytics_restaurants") {
		t.Fatalf("expected analytics_restaurants query, got %q", call.query)
	}
	if len(call.args) != 7 || call.args[0] != "rest-001" || call.args[1] != "org-001" {
		t.Fatalf("unexpected args: %#v", call.args)
	}
}

func TestPgxProjectionWriteRepository_UpsertMenuItemProjectionNormalizesExtraIDsJSON(t *testing.T) {
	testCases := []struct {
		name     string
		raw      []byte
		wantJSON string
	}{
		{name: "nil slice", raw: nil, wantJSON: "[]"},
		{name: "json null", raw: []byte("null"), wantJSON: "[]"},
		{name: "trimmed array", raw: []byte("  [\"extra-001\"]  "), wantJSON: "[\"extra-001\"]"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			spy := &projectionWriteExecSpy{}
			repository := newPgxProjectionWriteRepositoryWithExecer(spy)

			err := repository.UpsertMenuItemProjection(context.Background(), MenuItemProjectionRecord{
				MenuItemID:   "item-001",
				RestaurantID: "rest-001",
				CategoryID:   "cat-001",
				CategoryName: "Mains",
				Name:         "Grilled Salmon",
				Description:  "Fresh catch",
				Price:        24.5,
				ExtraIDsJSON: tc.raw,
				IsActive:     true,
			})
			if err != nil {
				t.Fatalf("UpsertMenuItemProjection returned error: %v", err)
			}

			if len(spy.calls) != 1 {
				t.Fatalf("expected one Exec call, got %d", len(spy.calls))
			}

			call := spy.calls[0]
			if !strings.Contains(call.query, "analytics_menu_items") {
				t.Fatalf("expected analytics_menu_items query, got %q", call.query)
			}
			if len(call.args) != 10 {
				t.Fatalf("expected 10 args, got %d", len(call.args))
			}
			gotExtraIDsJSON, ok := call.args[8].([]byte)
			if !ok {
				t.Fatalf("extra ids arg type = %T, want []byte", call.args[8])
			}
			if string(gotExtraIDsJSON) != tc.wantJSON {
				t.Fatalf("extra ids arg = %q, want %q", string(gotExtraIDsJSON), tc.wantJSON)
			}
		})
	}
}

func TestPgxProjectionWriteRepository_UpsertOrderFact(t *testing.T) {
	spy := &projectionWriteExecSpy{}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)
	occurredAt := time.Date(2026, time.May, 17, 12, 45, 0, 0, time.UTC)

	err := repository.UpsertOrderFact(context.Background(), OrderFactRecord{
		OrderID:        "order-001",
		OrganizationID: "org-001",
		RestaurantID:   "rest-001",
		ServiceDate:    "2026-05-17",
		OccurredAt:     occurredAt,
		ServiceMode:    "WAITER",
		TableID:        "table-12",
		TableNumber:    "12",
		GuestCount:     4,
		Subtotal:       80,
		DiscountAmount: 5,
		TotalAmount:    75,
		Status:         "PAID",
		PaymentStatus:  "SUCCEEDED",
		SourceEventID:  "event-order-001",
	})
	if err != nil {
		t.Fatalf("UpsertOrderFact returned error: %v", err)
	}

	if len(spy.calls) != 1 {
		t.Fatalf("expected one Exec call, got %d", len(spy.calls))
	}

	call := spy.calls[0]
	if !strings.Contains(call.query, "analytics_order_facts") {
		t.Fatalf("expected analytics_order_facts query, got %q", call.query)
	}
	if len(call.args) != 18 {
		t.Fatalf("expected 18 args, got %d", len(call.args))
	}
	if call.args[0] != "order-001" || call.args[2] != "rest-001" {
		t.Fatalf("unexpected args: %#v", call.args)
	}
}

func TestPgxProjectionWriteRepository_InsertOrderItemAndExtraFacts(t *testing.T) {
	spy := &projectionWriteExecSpy{}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)

	if err := repository.InsertOrderItemFact(context.Background(), OrderItemFactRecord{
		OrderID:        "order-001",
		OrganizationID: "org-001",
		RestaurantID:   "rest-001",
		MenuItemID:     "item-001",
		MenuItemName:   "Spring Rolls",
		CategoryID:     "cat-001",
		CategoryName:   "Appetizers",
		Quantity:       2,
		UnitPrice:      7.5,
		LineSubtotal:   15,
		LineTotal:      15,
	}); err != nil {
		t.Fatalf("InsertOrderItemFact returned error: %v", err)
	}

	if err := repository.InsertOrderExtraFact(context.Background(), OrderExtraFactRecord{
		OrderID:        "order-001",
		OrganizationID: "org-001",
		RestaurantID:   "rest-001",
		MenuItemID:     "item-001",
		ExtraID:        "extra-001",
		ExtraName:      "Extra Cheese",
		Quantity:       1,
		UnitPrice:      1.25,
		TotalPrice:     1.25,
	}); err != nil {
		t.Fatalf("InsertOrderExtraFact returned error: %v", err)
	}

	if len(spy.calls) != 2 {
		t.Fatalf("expected two Exec calls, got %d", len(spy.calls))
	}
	if !strings.Contains(spy.calls[0].query, "analytics_order_item_facts") {
		t.Fatalf("expected analytics_order_item_facts query, got %q", spy.calls[0].query)
	}
	if len(spy.calls[0].args) != 11 {
		t.Fatalf("expected 11 item args, got %d", len(spy.calls[0].args))
	}
	if !strings.Contains(spy.calls[1].query, "analytics_order_extra_facts") {
		t.Fatalf("expected analytics_order_extra_facts query, got %q", spy.calls[1].query)
	}
	if len(spy.calls[1].args) != 9 {
		t.Fatalf("expected 9 extra args, got %d", len(spy.calls[1].args))
	}
}

func TestPgxProjectionWriteRepository_UpsertRollupTables(t *testing.T) {
	spy := &projectionWriteExecSpy{}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)
	peakHour := 14

	err := repository.UpsertDailyRollup(context.Background(), DailyRollupWriteRecord{
		RestaurantID:      "rest-001",
		OrganizationID:    "org-001",
		Date:              "2026-05-17",
		RestaurantName:    "Olive Terrace",
		Timezone:          "Africa/Tunis",
		ServiceMode:       "WAITER",
		TotalRevenue:      1280.45,
		OrdersCount:       16,
		ServedCount:       12,
		CancelledCount:    1,
		AverageOrderValue: 80.03,
		PeakHour:          &peakHour,
	})
	if err != nil {
		t.Fatalf("UpsertDailyRollup returned error: %v", err)
	}

	err = repository.UpsertHourlyRollup(context.Background(), HourlyRollupWriteRecord{
		RestaurantID:         "rest-001",
		OrganizationID:       "org-001",
		Date:                 "2026-05-17",
		Hour:                 14,
		Revenue:              320,
		OrdersCount:          4,
		ActiveOrdersCount:    2,
		ServedOrdersCount:    1,
		CancelledOrdersCount: 0,
	})
	if err != nil {
		t.Fatalf("UpsertHourlyRollup returned error: %v", err)
	}

	if len(spy.calls) != 2 {
		t.Fatalf("expected two Exec calls, got %d", len(spy.calls))
	}
	if !strings.Contains(spy.calls[0].query, "analytics_daily_rollup") {
		t.Fatalf("expected analytics_daily_rollup query, got %q", spy.calls[0].query)
	}
	if len(spy.calls[0].args) != 12 {
		t.Fatalf("expected 12 daily args, got %d", len(spy.calls[0].args))
	}
	if !strings.Contains(spy.calls[1].query, "analytics_hourly_rollup") {
		t.Fatalf("expected analytics_hourly_rollup query, got %q", spy.calls[1].query)
	}
	if len(spy.calls[1].args) != 9 {
		t.Fatalf("expected 9 hourly args, got %d", len(spy.calls[1].args))
	}
}

func TestPgxProjectionWriteRepository_UpsertDimensionRollups(t *testing.T) {
	spy := &projectionWriteExecSpy{}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)

	calls := []struct {
		name      string
		run       func() error
		expectTbl string
		expectLen int
	}{
		{
			name: "item stats",
			run: func() error {
				return repository.UpsertItemStats(context.Background(), ItemStatsWriteRecord{
					RestaurantID:   "rest-001",
					OrganizationID: "org-001",
					MenuItemID:     "item-001",
					MenuItemName:   "Spring Rolls",
					CategoryID:     "cat-001",
					CategoryName:   "Appetizers",
					Date:           "2026-05-17",
					OrderedCount:   8,
					Revenue:        60,
				})
			},
			expectTbl: "analytics_item_stats",
			expectLen: 9,
		},
		{
			name: "category rollup",
			run: func() error {
				return repository.UpsertCategoryRollup(context.Background(), CategoryRollupWriteRecord{
					RestaurantID:   "rest-001",
					OrganizationID: "org-001",
					CategoryID:     "cat-001",
					CategoryName:   "Appetizers",
					Date:           "2026-05-17",
					OrderedCount:   8,
					Revenue:        60,
				})
			},
			expectTbl: "analytics_category_rollup",
			expectLen: 7,
		},
		{
			name: "extra stats",
			run: func() error {
				return repository.UpsertExtraStats(context.Background(), ExtraStatsWriteRecord{
					RestaurantID:   "rest-001",
					OrganizationID: "org-001",
					ExtraID:        "extra-001",
					ExtraName:      "Extra Cheese",
					Date:           "2026-05-17",
					OrderedCount:   5,
					Revenue:        6.25,
				})
			},
			expectTbl: "analytics_extra_stats",
			expectLen: 7,
		},
		{
			name: "status rollup",
			run: func() error {
				return repository.UpsertStatusRollup(context.Background(), StatusRollupWriteRecord{
					RestaurantID:   "rest-001",
					OrganizationID: "org-001",
					Date:           "2026-05-17",
					Status:         "PAID",
					OrdersCount:    12,
					Revenue:        900,
				})
			},
			expectTbl: "analytics_status_rollup",
			expectLen: 6,
		},
		{
			name: "feedback daily rollup",
			run: func() error {
				return repository.UpsertFeedbackDailyRollup(context.Background(), FeedbackDailyRollupWriteRecord{
					RestaurantID:   "rest-001",
					OrganizationID: "org-001",
					Date:           "2026-05-17",
					FeedbackCount:  6,
					RatingSum:      27,
					AverageRating:  4.5,
					CommentsCount:  4,
					Rating1Count:   0,
					Rating2Count:   0,
					Rating3Count:   1,
					Rating4Count:   1,
					Rating5Count:   4,
				})
			},
			expectTbl: "analytics_feedback_daily_rollup",
			expectLen: 12,
		},
	}

	for _, tc := range calls {
		if err := tc.run(); err != nil {
			t.Fatalf("%s returned error: %v", tc.name, err)
		}
	}

	if len(spy.calls) != len(calls) {
		t.Fatalf("expected %d Exec calls, got %d", len(calls), len(spy.calls))
	}

	for index, tc := range calls {
		call := spy.calls[index]
		if !strings.Contains(call.query, tc.expectTbl) {
			t.Fatalf("%s expected query containing %q, got %q", tc.name, tc.expectTbl, call.query)
		}
		if len(call.args) != tc.expectLen {
			t.Fatalf("%s expected %d args, got %d", tc.name, tc.expectLen, len(call.args))
		}
	}
}

func TestPgxProjectionWriteRepository_UpsertReplicaSyncState(t *testing.T) {
	spy := &projectionWriteExecSpy{}
	repository := newPgxProjectionWriteRepositoryWithExecer(spy)
	now := time.Date(2026, time.May, 17, 18, 0, 0, 0, time.UTC)

	err := repository.UpsertReplicaSyncState(context.Background(), ReplicaSyncStateRecord{
		SyncName:             "isolated-test-replica",
		PrimaryHighWatermark: &now,
		ReplicaHighWatermark: &now,
		LastSyncedAt:         &now,
		Status:               "healthy",
		DetailsJSON:          []byte(`{"mode":"copy-job"}`),
	})
	if err != nil {
		t.Fatalf("UpsertReplicaSyncState returned error: %v", err)
	}

	if len(spy.calls) != 1 {
		t.Fatalf("expected one Exec call, got %d", len(spy.calls))
	}

	call := spy.calls[0]
	if !strings.Contains(call.query, "analytics_replica_sync_state") {
		t.Fatalf("expected analytics_replica_sync_state query, got %q", call.query)
	}
	if len(call.args) != 6 || call.args[0] != "isolated-test-replica" {
		t.Fatalf("unexpected args: %#v", call.args)
	}
}
