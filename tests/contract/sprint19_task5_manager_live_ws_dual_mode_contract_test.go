package contract_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint19Task5ManagerLiveDualModeRouteActivatesOnApprovedAllowlist(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		analyticsLiveDualCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager"),
	)
	if err != nil {
		t.Fatalf("perform analytics websocket handshake: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusSwitchingProtocols)
	}

	if got := response.Header.Get("Sec-WebSocket-Protocol"); got != analyticsActiveRoleWebSocketProtocol {
		t.Fatalf("selected subprotocol = %q, want %q", got, analyticsActiveRoleWebSocketProtocol)
	}
}

func TestSprint19Task5ManagerLiveDualModePreservesOwnerRealtimeExclusion(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-owner-token": ownerClaims("org-001"),
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		analyticsLiveDualCarrierProtocols("analytics-owner-token", "analytics-session-ref-owner"),
	)
	if err != nil {
		t.Fatalf("perform analytics websocket handshake: %v", err)
	}

	envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusForbidden, envelope)
	}
	if envelope.Error.Code != "WEBSOCKET_OWNER_REALTIME_FORBIDDEN" {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_OWNER_REALTIME_FORBIDDEN")
	}
}

func TestSprint19Task5ManagerLiveDualModeFailsClosedOnActiveRoleMismatch(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		analyticsLiveDualCarrierProtocols("analytics-manager-token", "analytics-session-ref-context-mismatch-rest-999"),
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

func TestSprint22Task1AnalyticsFinalActiveRoleConsumerContract_ManagerLiveHandshakeRejectsBearerOnlyLegacyRoleFallback(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		[]string{
			analyticsActiveRoleWebSocketProtocol,
			analyticsBearerProtocolPrefix + base64.RawURLEncoding.EncodeToString([]byte("analytics-manager-token")),
		},
	)
	if err != nil {
		t.Fatalf("perform analytics websocket handshake: %v", err)
	}

	envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusUnauthorized, envelope)
	}
	if envelope.Error.Code != "WEBSOCKET_AUTH_MISSING" {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_AUTH_MISSING")
	}
	if envelope.Path != "/v1/manager/analytics/live" {
		t.Fatalf("path = %q, want %q", envelope.Path, "/v1/manager/analytics/live")
	}
}

func TestSprint19Task5ManagerLiveDualModeRejectsQueryParamAuthCarryover(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	query := url.Values{}
	query.Set("token", "analytics-manager-token")
	query.Set("activeRoleSessionRef", "analytics-session-ref-manager")

	response, err := performAnalyticsWebSocketHandshake(server.URL, "/v1/manager/analytics/live", query, nil)
	if err != nil {
		t.Fatalf("perform analytics websocket handshake: %v", err)
	}

	envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, http.StatusUnauthorized, envelope)
	}
	if envelope.Error.Code != "WEBSOCKET_AUTH_MISSING" {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, "WEBSOCKET_AUTH_MISSING")
	}
	if envelope.Path != "/v1/manager/analytics/live" {
		t.Fatalf("path = %q, want %q", envelope.Path, "/v1/manager/analytics/live")
	}
}

func TestSprint19Task5ManagerLiveDualModeReconnectKeepsReplayCursorQueryOnly(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	query := url.Values{}
	query.Set("lastEventAt", "2026-04-24T01:25:48Z")
	query.Set("lastEventId", "manager-live-event-001")

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		query,
		analyticsLiveDualCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager"),
	)
	if err != nil {
		t.Fatalf("perform analytics websocket reconnect handshake: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusSwitchingProtocols)
	}

	if got := response.Header.Get("Sec-WebSocket-Protocol"); got != analyticsActiveRoleWebSocketProtocol {
		t.Fatalf("selected subprotocol = %q, want %q", got, analyticsActiveRoleWebSocketProtocol)
	}
}
