package contract_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint18Task7ManagerLiveRouteIsProofOnlyRuntimeGated(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/live", "analytics-manager-token")
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestSprint18Task7ManagerLiveHandshakeFailsClosedOnActiveRoleMismatch(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		activeRoleRef    string
		wantStatusCode   int
		wantErrorCode    string
		wantResponsePath string
	}{
		{
			name:             "restaurant context mismatch",
			activeRoleRef:    "analytics-session-ref-context-mismatch-rest-999",
			wantStatusCode:   http.StatusForbidden,
			wantErrorCode:    "WEBSOCKET_AUTH_MISMATCH",
			wantResponsePath: "/v1/manager/analytics/live",
		},
		{
			name:             "role mismatch keeps owner live excluded from manager route",
			activeRoleRef:    "analytics-session-ref-role-mismatch-owner",
			wantStatusCode:   http.StatusForbidden,
			wantErrorCode:    "WEBSOCKET_AUTH_MISMATCH",
			wantResponsePath: "/v1/manager/analytics/live",
		},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(newAnalyticsContractRouter(map[string]middleware.AuthClaims{
				"analytics-manager-token": managerClaims("rest-001"),
			}))
			defer server.Close()

			response, err := performAnalyticsWebSocketHandshake(
				server.URL,
				"/v1/manager/analytics/live",
				nil,
				analyticsCarrierProtocols("analytics-manager-token", testCase.activeRoleRef),
			)
			if err != nil {
				t.Fatalf("perform analytics websocket handshake: %v", err)
			}
			if response.StatusCode == http.StatusSwitchingProtocols {
				_ = response.Body.Close()
				t.Fatalf("status = %d, want %d; websocket upgrade succeeded for active-role mismatch", response.StatusCode, testCase.wantStatusCode)
			}

			envelope := decodeAnalyticsHandshakeErrorEnvelope(t, response)
			if response.StatusCode != testCase.wantStatusCode {
				t.Fatalf("status = %d, want %d; envelope = %#v", response.StatusCode, testCase.wantStatusCode, envelope)
			}
			if envelope.Error.Code != testCase.wantErrorCode {
				t.Fatalf("error.code = %q, want %q", envelope.Error.Code, testCase.wantErrorCode)
			}
			if envelope.Path != testCase.wantResponsePath {
				t.Fatalf("path = %q, want %q", envelope.Path, testCase.wantResponsePath)
			}
		})
	}
}

func TestSprint18Task7ManagerLiveReconnectPreservesSharedCarrier(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouter(map[string]middleware.AuthClaims{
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
		analyticsCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager"),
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
