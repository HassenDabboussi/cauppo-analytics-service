package contract_test

import (
	"net/http"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

const sprint19Task4LaneBActiveRoleMismatchRef = "context-mismatch-rest-999"

func TestSprint22Task1AnalyticsFinalActiveRoleConsumerContract_ProtectedRestRoutesRejectSelectedRoleBearerFallbackWithoutActiveRoleCarrier(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(
		config.Config{},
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
			assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
}

func TestSprint19Task4LaneBFinalActiveRoleConsumerContract_ActiveRoleAuthorityDrivesProtectedRoutes(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(
		config.Config{},
		map[string]middleware.AuthClaims{
			"manager-token": managerClaims("rest-001"),
			"owner-token":   ownerClaims("org-001"),
		},
	)

	testCases := []struct {
		name       string
		path       string
		token      string
		statusCode int
		errorCode  string
	}{
		{name: "manager overview", path: "/v1/manager/analytics/overview", token: "manager-token", statusCode: http.StatusOK},
		{name: "manager stats", path: "/v1/manager/analytics/stats?period=week", token: "manager-token", statusCode: http.StatusOK},
		{name: "owner overview", path: "/v1/owner/analytics/overview", token: "owner-token", statusCode: http.StatusForbidden, errorCode: "FORBIDDEN"},
		{name: "owner stats", path: "/v1/owner/analytics/stats?period=week", token: "owner-token", statusCode: http.StatusForbidden, errorCode: "FORBIDDEN"},
		{name: "owner feedback global", path: "/v1/owner/analytics/feedback/global", token: "owner-token", statusCode: http.StatusForbidden, errorCode: "FORBIDDEN"},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := performAnalyticsRequestWithActiveRole(
				engine,
				http.MethodGet,
				testCase.path,
				testCase.token,
				sprint19Task4LaneBActiveRoleMismatchRef,
			)

			if testCase.statusCode == http.StatusOK {
				if response.Code != http.StatusOK {
					t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
				}
				return
			}

			assertErrorResponseCode(t, response, testCase.statusCode, testCase.errorCode)
		})
	}
}

func TestSprint19Task4LaneBLiveDualModeConsumerContract_OwnerSurfaceRemainsRestOnly(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(
		config.Config{},
		map[string]middleware.AuthClaims{
			"owner-token": ownerClaims("org-001"),
		},
	)

	response := performAnalyticsRequestWithActiveRole(
		engine,
		http.MethodGet,
		"/v1/owner/analytics/live",
		"owner-token",
		"proof-owner-rest-only-001",
	)

	assertErrorResponseCode(t, response, http.StatusNotFound, "NOT_FOUND")
}
