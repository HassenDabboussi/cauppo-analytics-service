package analytics

import (
	"context"
	"testing"
)

type fakeRollupFactReader struct {
	orderFacts []RollupOrderFact
	itemFacts  []RollupOrderItemFact
	extraFacts []RollupOrderExtraFact
	err        error
}

func (reader fakeRollupFactReader) ListOrderFactsByServiceDate(_ context.Context, _ string, _ string) ([]RollupOrderFact, error) {
	return reader.orderFacts, reader.err
}

func (reader fakeRollupFactReader) ListOrderItemFactsByServiceDate(_ context.Context, _ string, _ string) ([]RollupOrderItemFact, error) {
	return reader.itemFacts, reader.err
}

func (reader fakeRollupFactReader) ListOrderExtraFactsByServiceDate(_ context.Context, _ string, _ string) ([]RollupOrderExtraFact, error) {
	return reader.extraFacts, reader.err
}

type fakeRollupWriter struct {
	hourly     []HourlyRollupWriteRecord
	items      []ItemStatsWriteRecord
	categories []CategoryRollupWriteRecord
	extras     []ExtraStatsWriteRecord
	statuses   []StatusRollupWriteRecord
}

func (writer *fakeRollupWriter) UpsertHourlyRollup(_ context.Context, record HourlyRollupWriteRecord) error {
	writer.hourly = append(writer.hourly, record)
	return nil
}

func (writer *fakeRollupWriter) UpsertItemStats(_ context.Context, record ItemStatsWriteRecord) error {
	writer.items = append(writer.items, record)
	return nil
}

func (writer *fakeRollupWriter) UpsertCategoryRollup(_ context.Context, record CategoryRollupWriteRecord) error {
	writer.categories = append(writer.categories, record)
	return nil
}

func (writer *fakeRollupWriter) UpsertExtraStats(_ context.Context, record ExtraStatsWriteRecord) error {
	writer.extras = append(writer.extras, record)
	return nil
}

func (writer *fakeRollupWriter) UpsertStatusRollup(_ context.Context, record StatusRollupWriteRecord) error {
	writer.statuses = append(writer.statuses, record)
	return nil
}

func TestRollupFlushWorker_FlushServiceDateAggregatesFactsIntoRollups(t *testing.T) {
	worker := NewRollupFlushWorker(
		fakeRollupFactReader{
			orderFacts: []RollupOrderFact{
				{OrderID: "ord-1", OrganizationID: "org-1", RestaurantID: "rest-1", ServiceDate: "2026-05-17", OccurredHour: 12, Status: "PREPARING", TotalAmount: 50},
				{OrderID: "ord-2", OrganizationID: "org-1", RestaurantID: "rest-1", ServiceDate: "2026-05-17", OccurredHour: 12, Status: "SERVED", TotalAmount: 30},
				{OrderID: "ord-3", OrganizationID: "org-1", RestaurantID: "rest-1", ServiceDate: "2026-05-17", OccurredHour: 13, Status: "CANCELLED", TotalAmount: 20},
			},
			itemFacts: []RollupOrderItemFact{
				{OrganizationID: "org-1", RestaurantID: "rest-1", MenuItemID: "item-1", MenuItemName: "Spring Rolls", CategoryID: "cat-1", CategoryName: "Appetizers", Quantity: 2, LineTotal: 20},
				{OrganizationID: "org-1", RestaurantID: "rest-1", MenuItemID: "item-1", MenuItemName: "Spring Rolls", CategoryID: "cat-1", CategoryName: "Appetizers", Quantity: 1, LineTotal: 10},
				{OrganizationID: "org-1", RestaurantID: "rest-1", MenuItemID: "item-2", MenuItemName: "Pizza", CategoryID: "cat-2", CategoryName: "Mains", Quantity: 1, LineTotal: 40},
			},
			extraFacts: []RollupOrderExtraFact{
				{OrganizationID: "org-1", RestaurantID: "rest-1", ExtraID: "extra-1", ExtraName: "Cheese", Quantity: 2, TotalPrice: 5},
				{OrganizationID: "org-1", RestaurantID: "rest-1", ExtraID: "extra-1", ExtraName: "Cheese", Quantity: 1, TotalPrice: 2.5},
				{OrganizationID: "org-1", RestaurantID: "rest-1", ExtraID: "extra-2", ExtraName: "Sauce", Quantity: 1, TotalPrice: 1},
			},
		},
		&fakeRollupWriter{},
	)

	writer := worker.writer.(*fakeRollupWriter)
	if err := worker.FlushServiceDate(context.Background(), "rest-1", "2026-05-17"); err != nil {
		t.Fatalf("FlushServiceDate returned error: %v", err)
	}

	if len(writer.hourly) != 2 {
		t.Fatalf("expected 2 hourly rollups, got %d", len(writer.hourly))
	}
	if writer.hourly[0].Hour != 12 || writer.hourly[0].OrdersCount != 2 || writer.hourly[0].Revenue != 80 {
		t.Fatalf("unexpected first hourly rollup: %#v", writer.hourly[0])
	}
	if writer.hourly[0].ActiveOrdersCount != 1 || writer.hourly[0].ServedOrdersCount != 1 {
		t.Fatalf("unexpected hourly status counts: %#v", writer.hourly[0])
	}
	if writer.hourly[1].Hour != 13 || writer.hourly[1].CancelledOrdersCount != 1 {
		t.Fatalf("unexpected second hourly rollup: %#v", writer.hourly[1])
	}

	if len(writer.items) != 2 {
		t.Fatalf("expected 2 item stats rows, got %d", len(writer.items))
	}
	if writer.items[0].MenuItemID != "item-2" || writer.items[0].OrderedCount != 1 || writer.items[0].Revenue != 40 {
		t.Fatalf("unexpected item rollup: %#v", writer.items[0])
	}
	if writer.items[1].MenuItemID != "item-1" || writer.items[1].OrderedCount != 3 || writer.items[1].Revenue != 30 {
		t.Fatalf("unexpected second item rollup: %#v", writer.items[1])
	}

	if len(writer.categories) != 2 {
		t.Fatalf("expected 2 category rollups, got %d", len(writer.categories))
	}
	if writer.categories[0].CategoryID != "cat-2" || writer.categories[0].Revenue != 40 {
		t.Fatalf("unexpected category sort/order result: %#v", writer.categories[0])
	}

	if len(writer.extras) != 2 {
		t.Fatalf("expected 2 extra rollups, got %d", len(writer.extras))
	}
	if writer.extras[0].ExtraID != "extra-1" || writer.extras[0].OrderedCount != 3 || writer.extras[0].Revenue != 7.5 {
		t.Fatalf("unexpected extra rollup: %#v", writer.extras[0])
	}

	if len(writer.statuses) != 3 {
		t.Fatalf("expected 3 status rollups, got %d", len(writer.statuses))
	}
}

func TestRollupFlushWorker_FlushServiceDateNoFactsDoesNothing(t *testing.T) {
	writer := &fakeRollupWriter{}
	worker := NewRollupFlushWorker(
		fakeRollupFactReader{},
		writer,
	)

	if err := worker.FlushServiceDate(context.Background(), "rest-1", "2026-05-17"); err != nil {
		t.Fatalf("FlushServiceDate returned error: %v", err)
	}

	if len(writer.hourly)+len(writer.items)+len(writer.categories)+len(writer.extras)+len(writer.statuses) != 0 {
		t.Fatalf("expected no writes when no facts are present: %#v", writer)
	}
}
