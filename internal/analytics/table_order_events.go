package analytics

import "strings"

type OrderCreatedEventPayload struct {
	OrderID            string   `json:"orderId"`
	RestaurantID       string   `json:"restaurantId"`
	TableSessionID     *string  `json:"tableSessionId,omitempty"`
	ParticipationMode  *string  `json:"participationMode,omitempty"`
	ParticipantUserIDs []string `json:"participantUserIds,omitempty"`
	TotalPrice         float64  `json:"totalPrice,omitempty"`
	ItemCount          int      `json:"itemCount,omitempty"`
}

func CountablePlacedOrderDelta(payload OrderCreatedEventPayload) int64 {
	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return 0
	}

	return 1
}
