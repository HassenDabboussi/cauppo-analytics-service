package contract_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint20Task1OwnerAnalyticsActiveRoleOnlyProtectedIngressRejectsWhitespacePollutedActiveRoleCarrierAtPublicBoundary(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequestWithActiveRole(
		engine,
		http.MethodGet,
		"/v1/owner/analytics/overview",
		"analytics-owner-token",
		"  analytics-session-ref-owner-final  ",
	)

	assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
}

func TestSprint20Task1OwnerAnalyticsActiveRoleOnlyProtectedIngressRejectsForgedInternalActorHeadersAtPublicBoundary(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-owner-token": ownerClaims("org-001"),
	})

	request := httptest.NewRequest(http.MethodGet, "/v1/owner/analytics/overview", nil)
	request.Header.Set("Authorization", "Bearer analytics-owner-token")
	request.Header.Set(middleware.ActiveRoleHeaderName, "analytics-session-ref-owner-final")
	request.Header.Set("X-Cauppo-Actor-Subject", "forged-browser-owner-subject")
	request.Header.Set("X-Cauppo-Actor-Session", "forged-browser-owner-session")
	request.Header.Set("X-Cauppo-Actor-Role", middleware.RoleOwner)
	request.Header.Set("X-Cauppo-Actor-Context-Id", "org-999")
	request.Header.Set("X-Cauppo-Actor-Context-Type", "ORGANIZATION")

	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)

	assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
}
