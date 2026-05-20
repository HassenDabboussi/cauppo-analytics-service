package analytics

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/cauppo/analytics-service/internal/consumer"
)

type orderEventHandlerRepoSpy struct {
	orderFacts     []OrderFactRecord
	itemFacts      []OrderItemFactRecord
	extraFacts     []OrderExtraFactRecord
	recentOrders   []RecentOrderRecord
	recentActivity []RecentActivityRecord
	processedRows  []ProcessedEventRecord
}

func (spy *orderEventHandlerRepoSpy) RecordProcessedEvent(context.Context, ProcessedEventRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) ClaimProcessedEvent(_ context.Context, record ProcessedEventRecord) (bool, error) {
	spy.processedRows = append(spy.processedRows, record)
	return true, nil
}

func (spy *orderEventHandlerRepoSpy) UpsertRestaurantProjection(context.Context, RestaurantProjectionRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertStaffProjection(context.Context, StaffProjectionRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertMenuItemProjection(context.Context, MenuItemProjectionRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertExtraProjection(context.Context, ExtraProjectionRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertOrderFact(_ context.Context, record OrderFactRecord) error {
	spy.orderFacts = append(spy.orderFacts, record)
	return nil
}

func (spy *orderEventHandlerRepoSpy) InsertOrderItemFact(_ context.Context, record OrderItemFactRecord) error {
	spy.itemFacts = append(spy.itemFacts, record)
	return nil
}

func (spy *orderEventHandlerRepoSpy) InsertOrderExtraFact(_ context.Context, record OrderExtraFactRecord) error {
	spy.extraFacts = append(spy.extraFacts, record)
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertRecentOrder(_ context.Context, record RecentOrderRecord) error {
	spy.recentOrders = append(spy.recentOrders, record)
	return nil
}

func (spy *orderEventHandlerRepoSpy) AppendRecentActivity(_ context.Context, record RecentActivityRecord) error {
	spy.recentActivity = append(spy.recentActivity, record)
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertReplicaSyncState(context.Context, ReplicaSyncStateRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertDailyRollup(context.Context, DailyRollupWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertHourlyRollup(context.Context, HourlyRollupWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertItemStats(context.Context, ItemStatsWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertCategoryRollup(context.Context, CategoryRollupWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertExtraStats(context.Context, ExtraStatsWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertStatusRollup(context.Context, StatusRollupWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) UpsertFeedbackDailyRollup(context.Context, FeedbackDailyRollupWriteRecord) error {
	return nil
}

func (spy *orderEventHandlerRepoSpy) IncrementFeedbackDailyRollup(context.Context, FeedbackSubmissionRecord) error {
	return nil
}

type restaurantAnalyticsContextReaderStub struct {
	record RestaurantAnalyticsContext
	ok     bool
	err    error
}

func (stub restaurantAnalyticsContextReaderStub) GetRestaurantAnalyticsContext(context.Context, string) (RestaurantAnalyticsContext, bool, error) {
	return stub.record, stub.ok, stub.err
}

type liveCounterWriterSpy struct {
	created   []LiveCounterOrderCreatedRecord
	changes   []LiveCounterOrderStatusChangedRecord
	cancelled []LiveCounterOrderCancelledRecord
	paid      []LiveCounterOrderPaidRecord
}

func (spy *liveCounterWriterSpy) ApplyOrderCreated(_ context.Context, record LiveCounterOrderCreatedRecord) error {
	spy.created = append(spy.created, record)
	return nil
}

func (spy *liveCounterWriterSpy) ApplyOrderStatusChanged(_ context.Context, record LiveCounterOrderStatusChangedRecord) error {
	spy.changes = append(spy.changes, record)
	return nil
}

func (spy *liveCounterWriterSpy) ApplyOrderCancelled(_ context.Context, record LiveCounterOrderCancelledRecord) error {
	spy.cancelled = append(spy.cancelled, record)
	return nil
}

func (spy *liveCounterWriterSpy) ApplyOrderPaid(_ context.Context, record LiveCounterOrderPaidRecord) error {
	spy.paid = append(spy.paid, record)
	return nil
}

func TestOrderCreatedHandlerBuildsFactsAndLiveCounters(t *testing.T) {
	repository := &orderEventHandlerRepoSpy{}
	liveWriter := &liveCounterWriterSpy{}
	factory := NewOrderEventHandlerFactory(restaurantAnalyticsContextReaderStub{
		ok: true,
		record: RestaurantAnalyticsContext{
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
			RestaurantName: "North Branch",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "dine_in",
		},
	}, liveWriter)

	payload := mustJSONRawMessage(t, map[string]any{
		"orderId":        "ord-001",
		"organizationId": "org-001",
		"restaurantId":   "rest-001",
		"restaurantName": "North Branch",
		"tableId":        "table-12",
		"tableNumber":    "12",
		"subtotal":       42.5,
		"totalPrice":     50.0,
		"discountAmount": 2.5,
		"itemCount":      2,
		"guestCount":     3,
		"serviceMode":    "dine_in",
		"items": []map[string]any{
			{
				"menuItemId":     "item-001",
				"name":           "Risotto",
				"categoryId":     "cat-001",
				"categoryName":   "Main",
				"quantity":       2,
				"unitPrice":      20.0,
				"extrasPrice":    5.0,
				"discountAmount": 2.5,
				"lineTotal":      42.5,
				"extras": []map[string]any{
					{
						"extraId":   "extra-001",
						"name":      "Extra Cheese",
						"price":     2.5,
						"quantity":  1,
						"lineTotal": 2.5,
					},
				},
			},
		},
	})

	err := factory.OrderCreatedHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-order-created-001",
		EventType:  "order.created",
		Source:     "order-service",
		OccurredAt: time.Date(2026, time.May, 18, 10, 0, 0, 0, time.UTC),
		Tenant: consumer.Tenant{
			OrganizationID: pointerString("org-001"),
			RestaurantID:   pointerString("rest-001"),
		},
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("OrderCreatedHandler returned error: %v", err)
	}

	if len(repository.orderFacts) != 1 {
		t.Fatalf("order facts = %d, want %d", len(repository.orderFacts), 1)
	}
	if repository.orderFacts[0].ServiceDate != "2026-05-18" {
		t.Fatalf("service date = %q, want %q", repository.orderFacts[0].ServiceDate, "2026-05-18")
	}
	if repository.orderFacts[0].Status != defaultCreatedOrderStatus {
		t.Fatalf("status = %q, want %q", repository.orderFacts[0].Status, defaultCreatedOrderStatus)
	}
	if len(repository.itemFacts) != 1 {
		t.Fatalf("item facts = %d, want %d", len(repository.itemFacts), 1)
	}
	if len(repository.extraFacts) != 1 {
		t.Fatalf("extra facts = %d, want %d", len(repository.extraFacts), 1)
	}
	if len(repository.recentOrders) != 1 {
		t.Fatalf("recent orders = %d, want %d", len(repository.recentOrders), 1)
	}
	if len(liveWriter.created) != 1 {
		t.Fatalf("live created writes = %d, want %d", len(liveWriter.created), 1)
	}
	if liveWriter.created[0].TotalAmount != 50.0 {
		t.Fatalf("live created total = %.2f, want %.2f", liveWriter.created[0].TotalAmount, 50.0)
	}
}

func TestOrderStatusChangedHandlerUpdatesOrderFactAndLiveCounters(t *testing.T) {
	repository := &orderEventHandlerRepoSpy{}
	liveWriter := &liveCounterWriterSpy{}
	factory := NewOrderEventHandlerFactory(restaurantAnalyticsContextReaderStub{
		ok: true,
		record: RestaurantAnalyticsContext{
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "dine_in",
		},
	}, liveWriter)

	paidAt := "2026-05-18T10:15:00Z"
	payload := mustJSONRawMessage(t, map[string]any{
		"orderId":        "ord-001",
		"organizationId": "org-001",
		"restaurantId":   "rest-001",
		"previousStatus": "PREPARING",
		"newStatus":      "SERVED",
		"serviceMode":    "dine_in",
		"tableNumber":    "12",
		"totalPrice":     50.0,
		"itemCount":      2,
		"paidAt":         paidAt,
	})

	err := factory.OrderStatusChangedHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-order-status-001",
		EventType:  "order.status_changed",
		Source:     "order-service",
		OccurredAt: time.Date(2026, time.May, 18, 10, 15, 0, 0, time.UTC),
		Tenant: consumer.Tenant{
			OrganizationID: pointerString("org-001"),
			RestaurantID:   pointerString("rest-001"),
		},
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("OrderStatusChangedHandler returned error: %v", err)
	}

	if len(repository.orderFacts) != 1 {
		t.Fatalf("order facts = %d, want %d", len(repository.orderFacts), 1)
	}
	if repository.orderFacts[0].Status != "SERVED" {
		t.Fatalf("status = %q, want %q", repository.orderFacts[0].Status, "SERVED")
	}
	if repository.orderFacts[0].PaymentStatus != "SUCCEEDED" {
		t.Fatalf("payment status = %q, want %q", repository.orderFacts[0].PaymentStatus, "SUCCEEDED")
	}
	if len(liveWriter.changes) != 1 {
		t.Fatalf("live status writes = %d, want %d", len(liveWriter.changes), 1)
	}
	if liveWriter.changes[0].PreviousStatus != "PREPARING" || liveWriter.changes[0].NewStatus != "SERVED" {
		t.Fatalf("live status change = %#v, want PREPARING -> SERVED", liveWriter.changes[0])
	}
}

func TestOrderCancelledHandlerUpdatesOrderFactAndLiveCounters(t *testing.T) {
	repository := &orderEventHandlerRepoSpy{}
	liveWriter := &liveCounterWriterSpy{}
	factory := NewOrderEventHandlerFactory(restaurantAnalyticsContextReaderStub{
		ok: true,
		record: RestaurantAnalyticsContext{
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "dine_in",
		},
	}, liveWriter)

	cancelledAt := "2026-05-18T11:00:00Z"
	payload := mustJSONRawMessage(t, map[string]any{
		"orderId":        "ord-002",
		"organizationId": "org-001",
		"restaurantId":   "rest-001",
		"restaurantName": "North Branch",
		"tableNumber":    "12",
		"serviceMode":    "dine_in",
		"totalPrice":     32.5,
		"itemCount":      1,
		"cancelReason":   "Customer changed mind",
		"cancelledAt":    cancelledAt,
	})

	err := factory.OrderCancelledHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-order-cancelled-001",
		EventType:  "order.cancelled",
		Source:     "order-service",
		OccurredAt: time.Date(2026, time.May, 18, 11, 0, 0, 0, time.UTC),
		Tenant: consumer.Tenant{
			OrganizationID: pointerString("org-001"),
			RestaurantID:   pointerString("rest-001"),
		},
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("OrderCancelledHandler returned error: %v", err)
	}

	if len(repository.orderFacts) != 1 {
		t.Fatalf("order facts = %d, want %d", len(repository.orderFacts), 1)
	}
	if repository.orderFacts[0].Status != "CANCELLED" {
		t.Fatalf("status = %q, want %q", repository.orderFacts[0].Status, "CANCELLED")
	}
	if len(repository.recentOrders) != 1 {
		t.Fatalf("recent orders = %d, want %d", len(repository.recentOrders), 1)
	}
	if len(liveWriter.cancelled) != 1 {
		t.Fatalf("live cancelled writes = %d, want %d", len(liveWriter.cancelled), 1)
	}
}

func TestOrderPaidHandlerUpdatesOrderFactAndLiveCounters(t *testing.T) {
	repository := &orderEventHandlerRepoSpy{}
	liveWriter := &liveCounterWriterSpy{}
	factory := NewOrderEventHandlerFactory(restaurantAnalyticsContextReaderStub{
		ok: true,
		record: RestaurantAnalyticsContext{
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "SELF_SERVICE",
		},
	}, liveWriter)

	paidAt := "2026-05-18T12:15:00Z"
	payload := mustJSONRawMessage(t, map[string]any{
		"orderId":        "ord-003",
		"organizationId": "org-001",
		"restaurantId":   "rest-001",
		"restaurantName": "North Branch",
		"paidBy":         "cust-001",
		"tableNumber":    "15",
		"totalAmount":    41.5,
		"subtotal":       39.0,
		"discountAmount": 2.0,
		"cashierId":      "cashier-001",
		"serviceMode":    "SELF_SERVICE",
		"itemCount":      2,
		"paidAt":         paidAt,
		"items": []map[string]any{
			{
				"menuItemId":     "item-001",
				"name":           "Flat White",
				"categoryId":     "cat-002",
				"categoryName":   "Drinks",
				"quantity":       2,
				"unitPrice":      19.5,
				"extrasPrice":    0.0,
				"discountAmount": 2.0,
				"lineTotal":      39.0,
			},
		},
	})

	err := factory.OrderPaidHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-order-paid-001",
		EventType:  "order.paid",
		Source:     "order-service",
		OccurredAt: time.Date(2026, time.May, 18, 12, 15, 0, 0, time.UTC),
		Tenant: consumer.Tenant{
			OrganizationID: pointerString("org-001"),
			RestaurantID:   pointerString("rest-001"),
		},
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("OrderPaidHandler returned error: %v", err)
	}

	if len(repository.orderFacts) != 1 {
		t.Fatalf("order facts = %d, want %d", len(repository.orderFacts), 1)
	}
	if repository.orderFacts[0].Status != "PAID" {
		t.Fatalf("status = %q, want %q", repository.orderFacts[0].Status, "PAID")
	}
	if repository.orderFacts[0].PaymentStatus != "SUCCEEDED" {
		t.Fatalf("payment status = %q, want %q", repository.orderFacts[0].PaymentStatus, "SUCCEEDED")
	}
	if len(liveWriter.paid) != 1 {
		t.Fatalf("live paid writes = %d, want %d", len(liveWriter.paid), 1)
	}
	if liveWriter.paid[0].ServiceMode != "SELF_SERVICE" {
		t.Fatalf("live paid service mode = %q, want %q", liveWriter.paid[0].ServiceMode, "SELF_SERVICE")
	}
}

func TestPromoRedeemedHandlerAppendsRecentActivity(t *testing.T) {
	repository := &orderEventHandlerRepoSpy{}
	factory := NewOrderEventHandlerFactory(restaurantAnalyticsContextReaderStub{
		ok: true,
		record: RestaurantAnalyticsContext{
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
		},
	}, nil)

	payload := mustJSONRawMessage(t, map[string]any{
		"promotionId":    "promo-001",
		"orderId":        "ord-004",
		"organizationId": "org-001",
		"restaurantId":   "rest-001",
		"customerId":     "cust-001",
		"promoCode":      "SPRING",
		"discountAmount": 3.5,
		"redeemedAt":     "2026-05-18T13:00:00Z",
	})

	err := factory.PromoRedeemedHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-promo-001",
		EventType:  "promo.redeemed",
		Source:     "order-service",
		OccurredAt: time.Date(2026, time.May, 18, 13, 0, 0, 0, time.UTC),
		Tenant: consumer.Tenant{
			OrganizationID: pointerString("org-001"),
			RestaurantID:   pointerString("rest-001"),
		},
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("PromoRedeemedHandler returned error: %v", err)
	}
	if len(repository.recentActivity) != 1 {
		t.Fatalf("recent activity = %d, want %d", len(repository.recentActivity), 1)
	}
}

func mustJSONRawMessage(t *testing.T, value any) json.RawMessage {
	t.Helper()

	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	return raw
}

func pointerString(value string) *string {
	return &value
}
