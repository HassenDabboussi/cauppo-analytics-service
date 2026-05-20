package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
)

type readinessDatabasePingerStub struct{}

func (readinessDatabasePingerStub) Ping(context.Context) error { return nil }

type readinessRabbitStub struct {
	closed bool
}

func (stub readinessRabbitStub) IsClosed() bool { return stub.closed }

type readinessConsumerStub struct {
	brokerConnected bool
	consumerActive  bool
}

func (stub readinessConsumerStub) BrokerConnected() bool { return stub.brokerConnected }
func (stub readinessConsumerStub) ConsumerActive() bool  { return stub.consumerActive }

type mutableReadinessConsumerStub struct {
	brokerConnected bool
	consumerActive  bool
}

func (stub *mutableReadinessConsumerStub) BrokerConnected() bool { return stub.brokerConnected }
func (stub *mutableReadinessConsumerStub) ConsumerActive() bool  { return stub.consumerActive }

func TestReadyRouteReportsConsumerState(t *testing.T) {
	engine := New(config.Config{}, "test", Dependencies{
		Database:          readinessDatabasePingerStub{},
		RabbitMQ:          readinessRabbitStub{},
		AnalyticsConsumer: readinessConsumerStub{brokerConnected: true, consumerActive: false},
	})

	request := httptest.NewRequest(http.MethodGet, "/ready", nil)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var payload struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}

	if payload.Status != "degraded" {
		t.Fatalf("status = %q, want %q", payload.Status, "degraded")
	}
	if payload.Checks["analytics_consumer"] != "error: consumer inactive" {
		t.Fatalf("analytics_consumer = %q, want %q", payload.Checks["analytics_consumer"], "error: consumer inactive")
	}
}

func TestReadyRouteRecoversWhenConsumerReconnects(t *testing.T) {
	consumer := &mutableReadinessConsumerStub{brokerConnected: false, consumerActive: false}
	engine := New(config.Config{}, "test", Dependencies{
		Database:          readinessDatabasePingerStub{},
		RabbitMQ:          readinessRabbitStub{},
		AnalyticsConsumer: consumer,
	})

	firstRequest := httptest.NewRequest(http.MethodGet, "/ready", nil)
	firstResponse := httptest.NewRecorder()
	engine.ServeHTTP(firstResponse, firstRequest)

	var degradedPayload struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal(firstResponse.Body.Bytes(), &degradedPayload); err != nil {
		t.Fatalf("decode degraded readiness response: %v", err)
	}
	if degradedPayload.Status != "degraded" {
		t.Fatalf("first status = %q, want %q", degradedPayload.Status, "degraded")
	}
	if degradedPayload.Checks["analytics_consumer"] != "error: broker disconnected" {
		t.Fatalf("first analytics_consumer = %q, want %q", degradedPayload.Checks["analytics_consumer"], "error: broker disconnected")
	}

	consumer.brokerConnected = true
	consumer.consumerActive = true

	secondRequest := httptest.NewRequest(http.MethodGet, "/ready", nil)
	secondResponse := httptest.NewRecorder()
	engine.ServeHTTP(secondResponse, secondRequest)

	var recoveredPayload struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal(secondResponse.Body.Bytes(), &recoveredPayload); err != nil {
		t.Fatalf("decode recovered readiness response: %v", err)
	}
	if recoveredPayload.Status != "degraded" {
		t.Fatalf("second status = %q, want %q", recoveredPayload.Status, "degraded")
	}
	if recoveredPayload.Checks["analytics_consumer"] != "ok" {
		t.Fatalf("second analytics_consumer = %q, want %q", recoveredPayload.Checks["analytics_consumer"], "ok")
	}
}
