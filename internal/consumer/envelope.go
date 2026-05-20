package consumer

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Tenant struct {
	OrganizationID *string `json:"organizationId"`
	RestaurantID   *string `json:"restaurantId"`
}

type RawEnvelope struct {
	EventID      string          `json:"eventId"`
	EventType    string          `json:"eventType"`
	EventVersion string          `json:"eventVersion"`
	Source       string          `json:"source"`
	OccurredAt   time.Time       `json:"occurredAt"`
	TraceID      string          `json:"traceId"`
	Tenant       Tenant          `json:"tenant"`
	Payload      json.RawMessage `json:"payload"`
}

func ParseEnvelope(body []byte, routingKey string) (RawEnvelope, error) {
	var envelope RawEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return RawEnvelope{}, fmt.Errorf("decode event envelope: %w", err)
	}

	if err := envelope.Validate(routingKey); err != nil {
		return RawEnvelope{}, err
	}

	return envelope, nil
}

func (envelope RawEnvelope) Validate(routingKey string) error {
	if strings.TrimSpace(envelope.EventID) == "" {
		return fmt.Errorf("event envelope missing eventId")
	}
	if strings.TrimSpace(envelope.EventType) == "" {
		return fmt.Errorf("event envelope missing eventType")
	}
	if strings.TrimSpace(routingKey) != "" && envelope.EventType != routingKey {
		return fmt.Errorf("eventType %q does not match routing key %q", envelope.EventType, routingKey)
	}
	if strings.TrimSpace(envelope.Source) == "" {
		return fmt.Errorf("event envelope missing source")
	}
	if envelope.OccurredAt.IsZero() {
		return fmt.Errorf("event envelope missing occurredAt")
	}
	if len(envelope.Payload) == 0 || string(envelope.Payload) == "null" {
		return fmt.Errorf("event envelope missing payload")
	}

	restaurantID := ""
	if envelope.Tenant.RestaurantID != nil {
		restaurantID = strings.TrimSpace(*envelope.Tenant.RestaurantID)
	}
	if restaurantID == "" {
		return fmt.Errorf("event envelope missing tenant.restaurantId")
	}

	return nil
}
