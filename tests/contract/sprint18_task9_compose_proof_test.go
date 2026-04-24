package contract_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint18Task9ComposeBackedProofScenario_AnalyticsIngress(t *testing.T) {
	t.Parallel()

	t.Run("manager analytics REST still fails closed without an active-role header", func(t *testing.T) {
		t.Parallel()

		engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
			"manager-token": managerClaims("rest-001"),
		})

		response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token", "")
		assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
	})

	t.Run("owner analytics REST remains available once the proof-only active-role session resolves", func(t *testing.T) {
		t.Parallel()

		engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
			"owner-token": ownerClaims("org-001"),
		})

		response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token", "analytics-session-ref-owner")
		assertContractSuccessResponse(t, response, []string{
			"date",
			"organizationId",
			"organizationName",
			"totalRestaurants",
			"activeRestaurants",
			"aggregated",
			"byRestaurant",
			"freshness",
		})
	})

	t.Run("manager live analytics websocket upgrades with the shared proof carrier", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(newAnalyticsContractRouter(map[string]middleware.AuthClaims{
			"analytics-manager-token": managerClaims("rest-001"),
		}))
		defer server.Close()

		response, err := performAnalyticsWebSocketHandshake(
			server.URL,
			"/v1/manager/analytics/live",
			nil,
			analyticsCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager"),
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
	})
}
