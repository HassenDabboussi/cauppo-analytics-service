package contract_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint18Task7ManagerLiveHandshakeUsesActiveRoleAuthority(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		activeRoleRef    string
		wantStatusCode   int
		wantErrorCode    string
		wantResponsePath string
	}{
		{
			name:             "manager active role authority drives restaurant scope",
			activeRoleRef:    "analytics-session-ref-context-mismatch-rest-999",
			wantStatusCode:   http.StatusSwitchingProtocols,
			wantResponsePath: "/v1/manager/analytics/live",
		},
		{
			name:             "owner active role remains excluded from manager route",
			activeRoleRef:    "analytics-session-ref-role-mismatch-owner",
			wantStatusCode:   http.StatusForbidden,
			wantErrorCode:    "WEBSOCKET_OWNER_REALTIME_FORBIDDEN",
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
			if testCase.wantStatusCode == http.StatusSwitchingProtocols {
				defer func() { _ = response.Body.Close() }()
				if response.StatusCode != http.StatusSwitchingProtocols {
					t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusSwitchingProtocols)
				}
				if got := response.Header.Get("Sec-WebSocket-Protocol"); got != analyticsActiveRoleWebSocketProtocol {
					t.Fatalf("selected subprotocol = %q, want %q", got, analyticsActiveRoleWebSocketProtocol)
				}
				return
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
