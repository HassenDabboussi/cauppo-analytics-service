package contract_test

import (
	"testing"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
)

func TestSprint29Task8_TableOrderCreatedCountsAsOnePlacedOrder(t *testing.T) {
	tableSessionID := "session-1"
	participationMode := "SHARED_ORDER"
	payload := analytics.OrderCreatedEventPayload{
		OrderID:            "order-table-1",
		RestaurantID:       "rest-1",
		TableSessionID:     &tableSessionID,
		ParticipationMode:  &participationMode,
		ParticipantUserIDs: []string{"organizer-1", "participant-2", "participant-3"},
		TotalPrice:         64,
		ItemCount:          4,
	}

	if got := analytics.CountablePlacedOrderDelta(payload); got != 1 {
		t.Fatalf("CountablePlacedOrderDelta = %d, want 1", got)
	}
}

func TestSprint29Task8_InvalidOrderCreatedPayloadDoesNotIncrementCounters(t *testing.T) {
	payload := analytics.OrderCreatedEventPayload{
		RestaurantID:       "rest-1",
		ParticipantUserIDs: []string{"participant-1", "participant-2"},
	}

	if got := analytics.CountablePlacedOrderDelta(payload); got != 0 {
		t.Fatalf("CountablePlacedOrderDelta = %d, want 0", got)
	}
}
