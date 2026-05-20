package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cauppo/analytics-service/internal/consumer"
)

const defaultCreatedOrderStatus = "PENDING"

type RestaurantAnalyticsContext struct {
	OrganizationID string
	RestaurantID   string
	RestaurantName string
	Timezone       string
	ServiceMode    string
}

type RestaurantAnalyticsContextReader interface {
	GetRestaurantAnalyticsContext(ctx context.Context, restaurantID string) (RestaurantAnalyticsContext, bool, error)
}

type ManagerLiveCounterWriter interface {
	ApplyOrderCreated(ctx context.Context, record LiveCounterOrderCreatedRecord) error
	ApplyOrderStatusChanged(ctx context.Context, record LiveCounterOrderStatusChangedRecord) error
	ApplyOrderCancelled(ctx context.Context, record LiveCounterOrderCancelledRecord) error
	ApplyOrderPaid(ctx context.Context, record LiveCounterOrderPaidRecord) error
}

type LiveCounterOrderCreatedRecord struct {
	RestaurantID string
	ServiceDate  string
	TotalAmount  float64
}

type LiveCounterOrderStatusChangedRecord struct {
	RestaurantID   string
	ServiceDate    string
	PreviousStatus string
	NewStatus      string
}

type LiveCounterOrderCancelledRecord struct {
	RestaurantID string
	ServiceDate  string
}

type LiveCounterOrderPaidRecord struct {
	RestaurantID string
	ServiceDate  string
	ServiceMode  string
}

type OrderEventItemPayload struct {
	MenuItemID     string                   `json:"menuItemId"`
	Name           string                   `json:"name"`
	CategoryID     string                   `json:"categoryId"`
	CategoryName   string                   `json:"categoryName"`
	Quantity       int                      `json:"quantity"`
	UnitPrice      float64                  `json:"unitPrice"`
	ExtrasPrice    float64                  `json:"extrasPrice"`
	DiscountAmount float64                  `json:"discountAmount"`
	LineTotal      float64                  `json:"lineTotal"`
	Extras         []OrderEventExtraPayload `json:"extras"`
}

type OrderEventExtraPayload struct {
	ExtraID   string  `json:"extraId"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	Quantity  int     `json:"quantity"`
	LineTotal float64 `json:"lineTotal"`
}

type OrderCreatedAnalyticsPayload struct {
	OrderID            string                  `json:"orderId"`
	OrganizationID     string                  `json:"organizationId"`
	RestaurantID       string                  `json:"restaurantId"`
	RestaurantName     string                  `json:"restaurantName"`
	TableID            string                  `json:"tableId"`
	TableNumber        string                  `json:"tableNumber"`
	TableSessionID     *string                 `json:"tableSessionId"`
	ParticipationMode  *string                 `json:"participationMode"`
	CustomerID         string                  `json:"customerId"`
	OrganizerUserID    *string                 `json:"organizerUserId"`
	ParticipantUserIDs []string                `json:"participantUserIds"`
	Subtotal           float64                 `json:"subtotal"`
	TotalPrice         float64                 `json:"totalPrice"`
	DiscountAmount     float64                 `json:"discountAmount"`
	PromotionID        *string                 `json:"promotionId"`
	PromoCode          *string                 `json:"promoCode"`
	ItemCount          int                     `json:"itemCount"`
	GuestCount         int                     `json:"guestCount"`
	ServiceMode        string                  `json:"serviceMode"`
	Items              []OrderEventItemPayload `json:"items"`
}

type OrderStatusChangedAnalyticsPayload struct {
	OrderID            string   `json:"orderId"`
	OrganizationID     string   `json:"organizationId"`
	RestaurantID       string   `json:"restaurantId"`
	RestaurantName     string   `json:"restaurantName"`
	TableNumber        string   `json:"tableNumber"`
	TableSessionID     *string  `json:"tableSessionId"`
	ParticipationMode  *string  `json:"participationMode"`
	PreviousStatus     string   `json:"previousStatus"`
	NewStatus          string   `json:"newStatus"`
	ActorID            string   `json:"actorId"`
	ActorRole          string   `json:"actorRole"`
	ServiceMode        string   `json:"serviceMode"`
	AcceptedBy         string   `json:"acceptedBy"`
	CustomerID         string   `json:"customerId"`
	OrganizerUserID    string   `json:"organizerUserId"`
	ParticipantUserIDs []string `json:"participantUserIds"`
	TotalPrice         float64  `json:"totalPrice"`
	ItemCount          int      `json:"itemCount"`
	ServedAt           *string  `json:"servedAt"`
	PaidAt             *string  `json:"paidAt"`
	CancelledAt        *string  `json:"cancelledAt"`
}

type OrderCancelledAnalyticsPayload struct {
	OrderID           string  `json:"orderId"`
	OrganizationID    string  `json:"organizationId"`
	RestaurantID      string  `json:"restaurantId"`
	RestaurantName    string  `json:"restaurantName"`
	TableNumber       string  `json:"tableNumber"`
	TableSessionID    *string `json:"tableSessionId"`
	ParticipationMode *string `json:"participationMode"`
	CustomerID        string  `json:"customerId"`
	ServiceMode       string  `json:"serviceMode"`
	TotalPrice        float64 `json:"totalPrice"`
	ItemCount         int     `json:"itemCount"`
	CancelReason      *string `json:"cancelReason"`
	CancelledAt       *string `json:"cancelledAt"`
}

type OrderPaidAnalyticsPayload struct {
	OrderID           string                  `json:"orderId"`
	OrganizationID    string                  `json:"organizationId"`
	RestaurantID      string                  `json:"restaurantId"`
	RestaurantName    string                  `json:"restaurantName"`
	PaidBy            string                  `json:"paidBy"`
	TableNumber       string                  `json:"tableNumber"`
	TableSessionID    *string                 `json:"tableSessionId"`
	ParticipationMode *string                 `json:"participationMode"`
	TotalAmount       float64                 `json:"totalAmount"`
	Subtotal          float64                 `json:"subtotal"`
	DiscountAmount    float64                 `json:"discountAmount"`
	PromotionID       *string                 `json:"promotionId"`
	PromoCode         *string                 `json:"promoCode"`
	CashierID         string                  `json:"cashierId"`
	ServiceMode       string                  `json:"serviceMode"`
	ItemCount         int                     `json:"itemCount"`
	PaidAt            *string                 `json:"paidAt"`
	Items             []OrderEventItemPayload `json:"items"`
}

type PromoRedeemedAnalyticsPayload struct {
	PromotionID    string  `json:"promotionId"`
	OrderID        string  `json:"orderId"`
	OrganizationID string  `json:"organizationId"`
	RestaurantID   string  `json:"restaurantId"`
	CustomerID     string  `json:"customerId"`
	PromoCode      *string `json:"promoCode"`
	DiscountAmount float64 `json:"discountAmount"`
	RedeemedAt     string  `json:"redeemedAt"`
}

type OrderEventHandlerFactory struct {
	restaurantReader RestaurantAnalyticsContextReader
	liveWriter       ManagerLiveCounterWriter
}

func NewOrderEventHandlerFactory(restaurantReader RestaurantAnalyticsContextReader, liveWriter ManagerLiveCounterWriter) *OrderEventHandlerFactory {
	return &OrderEventHandlerFactory{
		restaurantReader: restaurantReader,
		liveWriter:       liveWriter,
	}
}

func (factory *OrderEventHandlerFactory) OrderCreatedHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeOrderCreatedAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, payload.OrganizationID, payload.RestaurantID, payload.RestaurantName, payload.ServiceMode)
		if err != nil {
			return err
		}

		serviceDate, err := serviceDateForEvent(envelope.OccurredAt, restaurantContext.Timezone)
		if err != nil {
			return err
		}

		if err := repository.UpsertOrderFact(ctx, OrderFactRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			ServiceDate:    serviceDate,
			OccurredAt:     envelope.OccurredAt.UTC(),
			ServiceMode:    firstNonEmpty(payload.ServiceMode, restaurantContext.ServiceMode),
			TableID:        strings.TrimSpace(payload.TableID),
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			GuestCount:     maxInt(payload.GuestCount, 1),
			Subtotal:       payload.Subtotal,
			DiscountAmount: payload.DiscountAmount,
			TotalAmount:    payload.TotalPrice,
			Status:         defaultCreatedOrderStatus,
			PaymentStatus:  "",
			SourceEventID:  envelope.EventID,
		}); err != nil {
			return err
		}

		for _, item := range payload.Items {
			lineSubtotal := item.LineTotal + item.DiscountAmount - item.ExtrasPrice
			if lineSubtotal < 0 {
				lineSubtotal = 0
			}

			if err := repository.InsertOrderItemFact(ctx, OrderItemFactRecord{
				OrderID:        payload.OrderID,
				OrganizationID: restaurantContext.OrganizationID,
				RestaurantID:   payload.RestaurantID,
				MenuItemID:     strings.TrimSpace(item.MenuItemID),
				MenuItemName:   strings.TrimSpace(item.Name),
				CategoryID:     strings.TrimSpace(item.CategoryID),
				CategoryName:   strings.TrimSpace(item.CategoryName),
				Quantity:       maxInt(item.Quantity, 1),
				UnitPrice:      item.UnitPrice,
				LineSubtotal:   lineSubtotal,
				LineTotal:      item.LineTotal,
			}); err != nil {
				return err
			}

			for _, extra := range item.Extras {
				if err := repository.InsertOrderExtraFact(ctx, OrderExtraFactRecord{
					OrderID:        payload.OrderID,
					OrganizationID: restaurantContext.OrganizationID,
					RestaurantID:   payload.RestaurantID,
					MenuItemID:     strings.TrimSpace(item.MenuItemID),
					ExtraID:        strings.TrimSpace(extra.ExtraID),
					ExtraName:      strings.TrimSpace(extra.Name),
					Quantity:       maxInt(extra.Quantity, 1),
					UnitPrice:      extra.Price,
					TotalPrice:     extra.LineTotal,
				}); err != nil {
					return err
				}
			}
		}

		if err := repository.UpsertRecentOrder(ctx, RecentOrderRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			TableID:        strings.TrimSpace(payload.TableID),
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			GuestCount:     maxInt(payload.GuestCount, 1),
			Status:         defaultCreatedOrderStatus,
			TotalAmount:    payload.TotalPrice,
			ItemCount:      maxInt(payload.ItemCount, len(payload.Items)),
			CreatedAt:      envelope.OccurredAt.UTC(),
		}); err != nil {
			return err
		}

		if factory.liveWriter != nil {
			if err := factory.liveWriter.ApplyOrderCreated(ctx, LiveCounterOrderCreatedRecord{
				RestaurantID: payload.RestaurantID,
				ServiceDate:  serviceDate,
				TotalAmount:  payload.TotalPrice,
			}); err != nil {
				return err
			}
		}

		return nil
	}
}

func (factory *OrderEventHandlerFactory) OrderStatusChangedHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeOrderStatusChangedAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, payload.OrganizationID, payload.RestaurantID, payload.RestaurantName, payload.ServiceMode)
		if err != nil {
			return err
		}

		serviceDate, err := serviceDateForEvent(envelope.OccurredAt, restaurantContext.Timezone)
		if err != nil {
			return err
		}

		paidAt, err := parseOptionalRFC3339(payload.PaidAt)
		if err != nil {
			return err
		}
		servedAt, err := parseOptionalRFC3339(payload.ServedAt)
		if err != nil {
			return err
		}
		cancelledAt, err := parseOptionalRFC3339(payload.CancelledAt)
		if err != nil {
			return err
		}

		paymentStatus := ""
		if paidAt != nil {
			paymentStatus = "SUCCEEDED"
		}

		if err := repository.UpsertOrderFact(ctx, OrderFactRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			ServiceDate:    serviceDate,
			OccurredAt:     envelope.OccurredAt.UTC(),
			PaidAt:         paidAt,
			CancelledAt:    cancelledAt,
			ServedAt:       servedAt,
			ServiceMode:    firstNonEmpty(payload.ServiceMode, restaurantContext.ServiceMode),
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			Subtotal:       payload.TotalPrice,
			TotalAmount:    payload.TotalPrice,
			Status:         strings.TrimSpace(payload.NewStatus),
			PaymentStatus:  paymentStatus,
			SourceEventID:  envelope.EventID,
		}); err != nil {
			return err
		}

		if err := repository.UpsertRecentOrder(ctx, RecentOrderRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			Status:         strings.TrimSpace(payload.NewStatus),
			TotalAmount:    payload.TotalPrice,
			ItemCount:      maxInt(payload.ItemCount, 0),
			CreatedAt:      envelope.OccurredAt.UTC(),
		}); err != nil {
			return err
		}

		if factory.liveWriter != nil {
			if err := factory.liveWriter.ApplyOrderStatusChanged(ctx, LiveCounterOrderStatusChangedRecord{
				RestaurantID:   payload.RestaurantID,
				ServiceDate:    serviceDate,
				PreviousStatus: payload.PreviousStatus,
				NewStatus:      payload.NewStatus,
			}); err != nil {
				return err
			}
		}

		return nil
	}
}

func (factory *OrderEventHandlerFactory) OrderCancelledHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeOrderCancelledAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, payload.OrganizationID, payload.RestaurantID, payload.RestaurantName, payload.ServiceMode)
		if err != nil {
			return err
		}

		cancelledAt, err := parseOptionalRFC3339(payload.CancelledAt)
		if err != nil {
			return err
		}

		serviceMoment := envelope.OccurredAt
		if cancelledAt != nil {
			serviceMoment = *cancelledAt
		}
		serviceDate, err := serviceDateForEvent(serviceMoment, restaurantContext.Timezone)
		if err != nil {
			return err
		}

		if err := repository.UpsertOrderFact(ctx, OrderFactRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			ServiceDate:    serviceDate,
			OccurredAt:     envelope.OccurredAt.UTC(),
			CancelledAt:    cancelledAt,
			ServiceMode:    firstNonEmpty(payload.ServiceMode, restaurantContext.ServiceMode),
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			TotalAmount:    payload.TotalPrice,
			Status:         "CANCELLED",
			SourceEventID:  envelope.EventID,
		}); err != nil {
			return err
		}

		if err := repository.UpsertRecentOrder(ctx, RecentOrderRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			Status:         "CANCELLED",
			TotalAmount:    payload.TotalPrice,
			ItemCount:      maxInt(payload.ItemCount, 0),
			CreatedAt:      envelope.OccurredAt.UTC(),
		}); err != nil {
			return err
		}

		if err := repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   "order_cancelled",
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.OrderID,
			Title:          fmt.Sprintf("Order %s cancelled", strings.TrimSpace(payload.OrderID)),
			DetailsJSON:    buildRecentActivityDetailsJSON("cancelReason", stringPointerValue(payload.CancelReason)),
			OccurredAt:     serviceMoment.UTC(),
		}); err != nil {
			return err
		}

		if factory.liveWriter != nil {
			if err := factory.liveWriter.ApplyOrderCancelled(ctx, LiveCounterOrderCancelledRecord{
				RestaurantID: payload.RestaurantID,
				ServiceDate:  serviceDate,
			}); err != nil {
				return err
			}
		}

		return nil
	}
}

func (factory *OrderEventHandlerFactory) OrderPaidHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeOrderPaidAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, payload.OrganizationID, payload.RestaurantID, payload.RestaurantName, payload.ServiceMode)
		if err != nil {
			return err
		}

		paidAt, err := parseOptionalRFC3339(payload.PaidAt)
		if err != nil {
			return err
		}

		serviceMoment := envelope.OccurredAt
		if paidAt != nil {
			serviceMoment = *paidAt
		}
		serviceDate, err := serviceDateForEvent(serviceMoment, restaurantContext.Timezone)
		if err != nil {
			return err
		}

		if err := repository.UpsertOrderFact(ctx, OrderFactRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			ServiceDate:    serviceDate,
			OccurredAt:     envelope.OccurredAt.UTC(),
			PaidAt:         paidAt,
			ServiceMode:    firstNonEmpty(payload.ServiceMode, restaurantContext.ServiceMode),
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			Subtotal:       payload.Subtotal,
			DiscountAmount: payload.DiscountAmount,
			TotalAmount:    payload.TotalAmount,
			Status:         "PAID",
			PaymentStatus:  "SUCCEEDED",
			SourceEventID:  envelope.EventID,
		}); err != nil {
			return err
		}

		if err := repository.UpsertRecentOrder(ctx, RecentOrderRecord{
			OrderID:        payload.OrderID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			TableNumber:    strings.TrimSpace(payload.TableNumber),
			Status:         "PAID",
			TotalAmount:    payload.TotalAmount,
			ItemCount:      maxInt(payload.ItemCount, len(payload.Items)),
			CreatedAt:      envelope.OccurredAt.UTC(),
		}); err != nil {
			return err
		}

		if err := repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   "order_paid",
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.OrderID,
			Title:          fmt.Sprintf("Order %s paid", strings.TrimSpace(payload.OrderID)),
			DetailsJSON: buildRecentActivityDetailsJSON(
				"paidBy", strings.TrimSpace(payload.PaidBy),
				"cashierId", strings.TrimSpace(payload.CashierID),
			),
			OccurredAt: serviceMoment.UTC(),
		}); err != nil {
			return err
		}

		if factory.liveWriter != nil {
			if err := factory.liveWriter.ApplyOrderPaid(ctx, LiveCounterOrderPaidRecord{
				RestaurantID: payload.RestaurantID,
				ServiceDate:  serviceDate,
				ServiceMode:  firstNonEmpty(payload.ServiceMode, restaurantContext.ServiceMode),
			}); err != nil {
				return err
			}
		}

		return nil
	}
}

func (factory *OrderEventHandlerFactory) PromoRedeemedHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodePromoRedeemedAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, payload.OrganizationID, payload.RestaurantID, "", "")
		if err != nil {
			return err
		}

		redeemedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(payload.RedeemedAt))
		if err != nil {
			return fmt.Errorf("parse promo.redeemed redeemedAt: %w", err)
		}

		return repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   "promotion_redeemed",
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.OrderID,
			Title:          fmt.Sprintf("Promotion redeemed on order %s", strings.TrimSpace(payload.OrderID)),
			DetailsJSON: buildRecentActivityDetailsJSON(
				"promotionId", strings.TrimSpace(payload.PromotionID),
				"promoCode", stringPointerValue(payload.PromoCode),
				"discountAmount", payload.DiscountAmount,
			),
			OccurredAt: redeemedAt.UTC(),
		})
	}
}

func (factory *OrderEventHandlerFactory) resolveRestaurantContext(ctx context.Context, organizationID string, restaurantID string, restaurantName string, serviceMode string) (RestaurantAnalyticsContext, error) {
	contextRecord := RestaurantAnalyticsContext{
		OrganizationID: strings.TrimSpace(organizationID),
		RestaurantID:   strings.TrimSpace(restaurantID),
		RestaurantName: strings.TrimSpace(restaurantName),
		Timezone:       "UTC",
		ServiceMode:    strings.TrimSpace(serviceMode),
	}

	if factory == nil || factory.restaurantReader == nil {
		return contextRecord, nil
	}

	resolved, ok, err := factory.restaurantReader.GetRestaurantAnalyticsContext(ctx, restaurantID)
	if err != nil {
		return RestaurantAnalyticsContext{}, err
	}
	if !ok {
		return contextRecord, nil
	}

	if strings.TrimSpace(resolved.OrganizationID) != "" {
		contextRecord.OrganizationID = strings.TrimSpace(resolved.OrganizationID)
	}
	if strings.TrimSpace(resolved.RestaurantName) != "" {
		contextRecord.RestaurantName = strings.TrimSpace(resolved.RestaurantName)
	}
	if strings.TrimSpace(resolved.Timezone) != "" {
		contextRecord.Timezone = strings.TrimSpace(resolved.Timezone)
	}
	if strings.TrimSpace(resolved.ServiceMode) != "" {
		contextRecord.ServiceMode = strings.TrimSpace(resolved.ServiceMode)
	}

	return contextRecord, nil
}

func decodeOrderCreatedAnalyticsPayload(raw json.RawMessage) (OrderCreatedAnalyticsPayload, error) {
	var payload OrderCreatedAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return OrderCreatedAnalyticsPayload{}, fmt.Errorf("decode order.created analytics payload: %w", err)
	}

	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return OrderCreatedAnalyticsPayload{}, fmt.Errorf("order.created analytics payload missing orderId or restaurantId")
	}

	return payload, nil
}

func decodeOrderStatusChangedAnalyticsPayload(raw json.RawMessage) (OrderStatusChangedAnalyticsPayload, error) {
	var payload OrderStatusChangedAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return OrderStatusChangedAnalyticsPayload{}, fmt.Errorf("decode order.status_changed analytics payload: %w", err)
	}

	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.RestaurantID) == "" || strings.TrimSpace(payload.NewStatus) == "" {
		return OrderStatusChangedAnalyticsPayload{}, fmt.Errorf("order.status_changed analytics payload missing required identifiers")
	}

	return payload, nil
}

func decodeOrderCancelledAnalyticsPayload(raw json.RawMessage) (OrderCancelledAnalyticsPayload, error) {
	var payload OrderCancelledAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return OrderCancelledAnalyticsPayload{}, fmt.Errorf("decode order.cancelled analytics payload: %w", err)
	}

	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return OrderCancelledAnalyticsPayload{}, fmt.Errorf("order.cancelled analytics payload missing orderId or restaurantId")
	}

	return payload, nil
}

func decodeOrderPaidAnalyticsPayload(raw json.RawMessage) (OrderPaidAnalyticsPayload, error) {
	var payload OrderPaidAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return OrderPaidAnalyticsPayload{}, fmt.Errorf("decode order.paid analytics payload: %w", err)
	}

	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return OrderPaidAnalyticsPayload{}, fmt.Errorf("order.paid analytics payload missing orderId or restaurantId")
	}

	return payload, nil
}

func decodePromoRedeemedAnalyticsPayload(raw json.RawMessage) (PromoRedeemedAnalyticsPayload, error) {
	var payload PromoRedeemedAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return PromoRedeemedAnalyticsPayload{}, fmt.Errorf("decode promo.redeemed analytics payload: %w", err)
	}

	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.RestaurantID) == "" || strings.TrimSpace(payload.PromotionID) == "" {
		return PromoRedeemedAnalyticsPayload{}, fmt.Errorf("promo.redeemed analytics payload missing required identifiers")
	}

	return payload, nil
}

func serviceDateForEvent(occurredAt time.Time, timezone string) (string, error) {
	location, err := time.LoadLocation(firstNonEmpty(timezone, "UTC"))
	if err != nil {
		return "", err
	}

	return occurredAt.In(location).Format("2006-01-02"), nil
}

func parseOptionalRFC3339(value *string) (*time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}

	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*value))
	if err != nil {
		return nil, err
	}

	parsed = parsed.UTC()
	return &parsed, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}

func maxInt(value int, fallback int) int {
	if value > 0 {
		return value
	}

	return fallback
}

func buildRecentActivityDetailsJSON(entries ...any) []byte {
	if len(entries) == 0 {
		return []byte(`{}`)
	}

	details := map[string]any{}
	for index := 0; index+1 < len(entries); index += 2 {
		key, ok := entries[index].(string)
		if !ok || strings.TrimSpace(key) == "" {
			continue
		}

		value := entries[index+1]
		switch typed := value.(type) {
		case string:
			if strings.TrimSpace(typed) == "" {
				continue
			}
			details[key] = strings.TrimSpace(typed)
		case nil:
			continue
		default:
			details[key] = typed
		}
	}

	if len(details) == 0 {
		return []byte(`{}`)
	}

	encoded, err := json.Marshal(details)
	if err != nil {
		return []byte(`{}`)
	}

	return encoded
}

func stringPointerValue(value *string) string {
	if value == nil {
		return ""
	}

	return strings.TrimSpace(*value)
}
