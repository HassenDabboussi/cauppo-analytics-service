package contract_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint19Task7AnalyticsCutoffCertification_EveryMigratedRestIngressRejectsLegacyBearerOnlyAdmissionOnNormalRuntime(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		map[string]middleware.AuthClaims{
			"manager-token": managerClaims("rest-001"),
			"owner-token":   ownerClaims("org-001"),
		},
	)

	testCases := []struct {
		name  string
		path  string
		token string
	}{
		{name: "manager overview", path: "/v1/manager/analytics/overview", token: "manager-token"},
		{name: "manager stats", path: "/v1/manager/analytics/stats?period=week", token: "manager-token"},
		{name: "owner overview", path: "/v1/owner/analytics/overview", token: "owner-token"},
		{name: "owner stats", path: "/v1/owner/analytics/stats?period=week", token: "owner-token"},
		{name: "owner feedback global", path: "/v1/owner/analytics/feedback/global", token: "owner-token"},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, testCase.path, testCase.token, "")
			if response.Code == http.StatusOK || response.Code == http.StatusCreated {
				t.Fatalf("legacy bearer-only admission still succeeded for %s: status = %d, body = %s", testCase.path, response.Code, response.Body.String())
			}
			if response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d or %d as a cutoff blocker; body = %s", response.Code, http.StatusUnauthorized, http.StatusForbidden, response.Body.String())
			}
		})
	}
}

func TestSprint19Task7AnalyticsCutoffCertification_ManagerLiveHandshakeRunsOnNormalRuntimeWithoutProofGate(t *testing.T) {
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
		t.Fatalf("expected manager live handshake to succeed on the normal runtime path, got error: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 8*1024))
		t.Fatalf("status = %d, want %d; body = %s", response.StatusCode, http.StatusSwitchingProtocols, string(body))
	}
}
