package contract_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

var _ analytics.OwnerAggregateRepository = panicOwnerAggregateRepo{}

func TestSprint18Task5ManagerAnalyticsRestRequiresActiveRoleHeader(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token", "")

	assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
}

func TestSprint18Task5OwnerAnalyticsRestRejectsInvalidActiveRoleBeforeAggregateLookup(t *testing.T) {
	t.Parallel()

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier: fakeVerifier{tokens: map[string]middleware.AuthClaims{
				"owner-token": ownerClaims("org-001"),
			}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     panicOwnerAggregateRepo{},
		},
	)

	for _, path := range []string{
		"/v1/owner/analytics/overview",
		"/v1/owner/analytics/feedback/global",
	} {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, path, "owner-token", "proof-only-owner-revoked")

			assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}
}

func TestSprint18Task5ManagerAnalyticsRestUsesActiveRoleAuthorityOverLegacyBearerContext(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token", "context-mismatch-rest-999")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body = %s", err, response.Body.String())
	}

	assertJSONStringFieldEquals(t, payload, "restaurantId", "rest-999")
}

func TestSprint18Task5LiveBootPathRequiresActiveRoleOnlyByDefault(t *testing.T) {
	t.Parallel()

	engine := analyticsrouter.New(
		config.Config{},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier: fakeVerifier{tokens: map[string]middleware.AuthClaims{
				"owner-token": ownerClaims("org-001"),
			}},
			OwnerAggregateRepo: fakeOwnerAggregateRepo{capturedAt: time.Date(2026, time.April, 3, 16, 0, 0, 0, time.UTC)},
		},
	)

	response := performAnalyticsRequestWithActiveRole(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token", "")
	assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
}

type panicOwnerAggregateRepo struct{}

func (panicOwnerAggregateRepo) GetOrgOverview(context.Context, string, string) (analytics.OrgOverview, bool, error) {
	panic("owner aggregate lookup should not execute before active-role auth succeeds")
}

func performAnalyticsRequestWithActiveRole(engine http.Handler, method string, path string, token string, activeRole string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if activeRole != "" {
		request.Header.Set("X-Cauppo-Active-Role", activeRole)
	}

	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)

	return response
}
