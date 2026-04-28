package contract_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint19Task8AnalyticsActiveRoleOnlyContract_FinalRestIngressUsesActiveRoleAuthorityInsteadOfLegacyBearerClaims(t *testing.T) {
	t.Parallel()

	staleManager := managerClaims("rest-001")
	staleManager.Role = "OWNER"
	staleManager.ContextType = "ORGANIZATION"
	staleManager.ContextID = "org-stale-owner"
	staleManager.OrganizationID = "org-stale-owner"
	staleManager.RestaurantID = ""

	staleOwner := ownerClaims("org-001")
	staleOwner.Role = "MANAGER"
	staleOwner.ContextType = "RESTAURANT"
	staleOwner.ContextID = "rest-stale-manager"
	staleOwner.RestaurantID = "rest-stale-manager"
	staleOwner.OrganizationID = ""

	engine := newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"stale-manager-token": staleManager,
		"stale-owner-token":   staleOwner,
	})

	testCases := []struct {
		name       string
		path       string
		token      string
		sessionRef string
	}{
		{name: "manager overview", path: "/v1/manager/analytics/overview", token: "stale-manager-token", sessionRef: "analytics-session-ref-manager-final"},
		{name: "owner feedback global", path: "/v1/owner/analytics/feedback/global", token: "stale-owner-token", sessionRef: "analytics-session-ref-owner-final"},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, testCase.path, testCase.token, testCase.sessionRef)
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
			}
		})
	}
}

func TestSprint19Task8AnalyticsActiveRoleOnlyContract_FinalRestIngressAcceptsIdentityBearerWithActiveRoleAuthority(t *testing.T) {
	t.Parallel()

	identityOnlyClaims := middleware.AuthClaims{
		UserID:           "owner-user-001",
		ZitadelSessionID: "owner-session-001",
		ClientID:         "frontend-client",
	}

	engine := newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"identity-owner-token": identityOnlyClaims,
	})

	response := performAnalyticsRequestWithActiveRole(
		engine,
		http.MethodGet,
		"/v1/owner/analytics/overview",
		"identity-owner-token",
		"analytics-session-ref-owner-final",
	)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
}

func TestSprint19Task8AnalyticsActiveRoleOnlyContract_FinalManagerHandshakeUsesActiveRoleAuthorityInsteadOfLegacyBearerClaims(t *testing.T) {
	t.Parallel()

	staleManager := managerClaims("rest-001")
	staleManager.Role = "OWNER"
	staleManager.ContextType = "ORGANIZATION"
	staleManager.ContextID = "org-stale-owner"
	staleManager.OrganizationID = "org-stale-owner"
	staleManager.RestaurantID = ""

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"stale-manager-token": staleManager,
	}))
	defer server.Close()

	response, err := performAnalyticsWebSocketHandshake(
		server.URL,
		"/v1/manager/analytics/live",
		nil,
		analyticsLiveDualCarrierProtocols("stale-manager-token", "analytics-session-ref-manager-final"),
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
