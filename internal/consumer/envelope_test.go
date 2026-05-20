package consumer

import "testing"

func TestParseEnvelopeAcceptsValidRestaurantScopedEvent(t *testing.T) {
	body := []byte(`{
		"eventId": "evt-001",
		"eventType": "order.created",
		"eventVersion": "1.0.0",
		"source": "order-service",
		"occurredAt": "2026-05-17T12:34:56Z",
		"traceId": "trace-001",
		"tenant": {
			"organizationId": "org-001",
			"restaurantId": "rest-001"
		},
		"payload": {
			"orderId": "ord-001"
		}
	}`)

	envelope, err := ParseEnvelope(body, "order.created")
	if err != nil {
		t.Fatalf("ParseEnvelope returned error: %v", err)
	}

	if envelope.EventID != "evt-001" {
		t.Fatalf("eventId = %q, want %q", envelope.EventID, "evt-001")
	}
	if envelope.EventType != "order.created" {
		t.Fatalf("eventType = %q, want %q", envelope.EventType, "order.created")
	}
}

func TestParseEnvelopeRejectsRoutingKeyMismatch(t *testing.T) {
	body := []byte(`{
		"eventId": "evt-001",
		"eventType": "order.paid",
		"eventVersion": "1.0.0",
		"source": "order-service",
		"occurredAt": "2026-05-17T12:34:56Z",
		"traceId": "trace-001",
		"tenant": {
			"restaurantId": "rest-001"
		},
		"payload": {
			"orderId": "ord-001"
		}
	}`)

	if _, err := ParseEnvelope(body, "order.created"); err == nil {
		t.Fatal("ParseEnvelope succeeded, want routing key mismatch error")
	}
}

func TestParseEnvelopeRejectsMissingRestaurantScope(t *testing.T) {
	body := []byte(`{
		"eventId": "evt-001",
		"eventType": "feedback.submitted",
		"eventVersion": "2.0.0",
		"source": "feedback-service",
		"occurredAt": "2026-05-17T12:34:56Z",
		"traceId": "trace-001",
		"tenant": {
			"organizationId": "org-001"
		},
		"payload": {
			"feedbackId": "fb-001"
		}
	}`)

	if _, err := ParseEnvelope(body, "feedback.submitted"); err == nil {
		t.Fatal("ParseEnvelope succeeded, want tenant.restaurantId validation error")
	}
}
