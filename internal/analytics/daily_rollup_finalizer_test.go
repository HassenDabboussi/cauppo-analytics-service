package analytics

import (
	"context"
	"testing"
	"time"
)

type fakeDailyRollupFactReader struct {
	orderFacts []DailyFinalizerOrderFact
	err        error
}

func (reader fakeDailyRollupFactReader) ListOrderFactsForRestaurant(_ context.Context, _ string) ([]DailyFinalizerOrderFact, error) {
	return reader.orderFacts, reader.err
}

type fakeDailyRollupWriter struct {
	writes []DailyRollupWriteRecord
}

func (writer *fakeDailyRollupWriter) UpsertDailyRollup(_ context.Context, record DailyRollupWriteRecord) error {
	writer.writes = append(writer.writes, record)
	return nil
}

func TestDailyRollupFinalizer_UsesRestaurantTimezoneForServiceDate(t *testing.T) {
	writer := &fakeDailyRollupWriter{}
	finalizer := NewDailyRollupFinalizer(
		fakeDailyRollupFactReader{
			orderFacts: []DailyFinalizerOrderFact{
				{
					OrganizationID: "org-1",
					RestaurantID:   "rest-1",
					OccurredAt:     time.Date(2026, time.May, 17, 23, 30, 0, 0, time.UTC),
					Status:         "SERVED",
					TotalAmount:    100,
				},
				{
					OrganizationID: "org-1",
					RestaurantID:   "rest-1",
					OccurredAt:     time.Date(2026, time.May, 17, 20, 0, 0, 0, time.UTC),
					Status:         "CANCELLED",
					TotalAmount:    20,
				},
			},
		},
		writer,
	)

	err := finalizer.FinalizeServiceDate(context.Background(), DailyFinalizerRestaurant{
		RestaurantID:   "rest-1",
		OrganizationID: "org-1",
		RestaurantName: "Olive Terrace",
		Timezone:       "Africa/Tunis",
		ServiceMode:    "WAITER",
	}, "2026-05-18")
	if err != nil {
		t.Fatalf("FinalizeServiceDate returned error: %v", err)
	}

	if len(writer.writes) != 1 {
		t.Fatalf("expected one daily rollup write, got %d", len(writer.writes))
	}

	write := writer.writes[0]
	if write.Date != "2026-05-18" || write.OrdersCount != 1 || write.TotalRevenue != 100 {
		t.Fatalf("unexpected timezone-filtered write: %#v", write)
	}
	if write.ServedCount != 1 || write.CancelledCount != 0 {
		t.Fatalf("unexpected status counts: %#v", write)
	}
	if write.PeakHour == nil || *write.PeakHour != 0 {
		t.Fatalf("expected peak hour 0 local time, got %#v", write.PeakHour)
	}
}

func TestDailyRollupFinalizer_ComputesPeakHourAndAverageOrderValue(t *testing.T) {
	writer := &fakeDailyRollupWriter{}
	finalizer := NewDailyRollupFinalizer(
		fakeDailyRollupFactReader{
			orderFacts: []DailyFinalizerOrderFact{
				{OrganizationID: "org-1", RestaurantID: "rest-1", OccurredAt: time.Date(2026, time.May, 17, 10, 0, 0, 0, time.UTC), Status: "PREPARING", TotalAmount: 50},
				{OrganizationID: "org-1", RestaurantID: "rest-1", OccurredAt: time.Date(2026, time.May, 17, 10, 45, 0, 0, time.UTC), Status: "SERVED", TotalAmount: 60},
				{OrganizationID: "org-1", RestaurantID: "rest-1", OccurredAt: time.Date(2026, time.May, 17, 9, 30, 0, 0, time.UTC), Status: "CANCELLED", TotalAmount: 20},
			},
		},
		writer,
	)

	err := finalizer.FinalizeServiceDate(context.Background(), DailyFinalizerRestaurant{
		RestaurantID:   "rest-1",
		OrganizationID: "org-1",
		RestaurantName: "Olive Terrace",
		Timezone:       "UTC",
		ServiceMode:    "WAITER",
	}, "2026-05-17")
	if err != nil {
		t.Fatalf("FinalizeServiceDate returned error: %v", err)
	}

	if len(writer.writes) != 1 {
		t.Fatalf("expected one daily rollup write, got %d", len(writer.writes))
	}

	write := writer.writes[0]
	if write.TotalRevenue != 130 || write.OrdersCount != 3 {
		t.Fatalf("unexpected totals: %#v", write)
	}
	if write.AverageOrderValue != (130.0 / 3.0) {
		t.Fatalf("unexpected average order value: %#v", write)
	}
	if write.PeakHour == nil || *write.PeakHour != 10 {
		t.Fatalf("expected peak hour 10, got %#v", write.PeakHour)
	}
	if write.ServedCount != 1 || write.CancelledCount != 1 {
		t.Fatalf("unexpected status counts: %#v", write)
	}
}
