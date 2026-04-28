package contract_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint20Task1ManagerLiveActiveRoleOnlyHandshakeRejectsWhitespacePollutedBearerCarrierAtBoundary(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		analyticsLiveDualCarrierProtocols(" analytics-manager-token ", "analytics-session-ref-manager-final"),
	)
	if err != nil {
		t.Fatalf("perform analytics websocket handshake: %v", err)
	}

	envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusForbidden, envelope)
	}
	if envelope.Error.Code != "WEBSOCKET_AUTH_MISMATCH" {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_AUTH_MISMATCH")
	}
	if envelope.Path != "/v1/manager/analytics/live" {
		t.Fatalf("path = %q, want %q", envelope.Path, "/v1/manager/analytics/live")
	}
}

func TestSprint20Task1ManagerLiveActiveRoleOnlyHandshakeReturnsSessionRevokedWhenIntrospectionResolvesRevokedSession(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		analyticsLiveDualCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager-final-terminated"),
	)
	if err != nil {
		t.Fatalf("perform analytics websocket handshake: %v", err)
	}

	envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusUnauthorized, envelope)
	}
	if envelope.Error.Code != "WEBSOCKET_SESSION_REVOKED" {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_SESSION_REVOKED")
	}
	if envelope.Path != "/v1/manager/analytics/live" {
		t.Fatalf("path = %q, want %q", envelope.Path, "/v1/manager/analytics/live")
	}
}
