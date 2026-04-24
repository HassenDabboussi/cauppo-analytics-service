package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

var _ analytics.ManagerLiveRepository = fakeLiveRepo{}

type fakeLiveRepo struct {
	capturedAt time.Time
}

func (repo fakeLiveRepo) GetTodayOverview(_ context.Context, restaurantID, date string) (analytics.LiveOverview, bool, error) {
	if restaurantID != "rest-001" {
		return analytics.LiveOverview{}, false, nil
	}

	return analytics.LiveOverview{
		Date:              date,
		RestaurantID:      restaurantID,
		TodayRevenue:      1250.50,
		TodayOrdersCount:  45,
		TodayAverageOrder: 27.79,
		ActiveOrdersCount: 5,
		ServedOrdersCount: 40,
		CapturedAt:        repo.capturedAt,
	}, true, nil
}

type fakeVerifier struct {
	tokens map[string]middleware.AuthClaims
}

func (f fakeVerifier) Verify(_ context.Context, token string) (middleware.AuthClaims, error) {
	claims, ok := f.tokens[token]
	if !ok {
		return middleware.AuthClaims{}, errors.New("unknown test token")
	}

	return claims, nil
}

type managerOverviewResponse struct {
	TodayRevenue     float64        `json:"todayRevenue"`
	TodayOrdersCount int64          `json:"todayOrdersCount"`
	Freshness        overviewStatus `json:"freshness"`
}

type overviewStatus struct {
	Status string `json:"status"`
	AsOf   string `json:"asOf"`
	Source string `json:"source"`
}

func TestManagerAnalyticsOverview_LiveCountersAvailable_UsesRedisBackedFreshMetrics(t *testing.T) {
	engine := newAnalyticsIntegrationRouter(
		map[string]middleware.AuthClaims{
			"manager-token": managerClaims("rest-001"),
		},
		fakeLiveRepo{capturedAt: time.Now().UTC()},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload managerOverviewResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.TodayRevenue != 1250.50 {
		t.Fatalf("todayRevenue = %.2f, want %.2f", payload.TodayRevenue, 1250.50)
	}

	if payload.TodayOrdersCount != 45 {
		t.Fatalf("todayOrdersCount = %d, want %d", payload.TodayOrdersCount, 45)
	}

	if payload.Freshness.Status != "fresh" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "fresh")
	}

	if payload.Freshness.Source != "redis" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "redis")
	}

	if payload.Freshness.AsOf == "" {
		t.Fatal("freshness.asOf is empty")
	}

	if _, err := time.Parse(time.RFC3339, payload.Freshness.AsOf); err != nil {
		t.Fatalf("freshness.asOf = %q, want RFC3339: %v", payload.Freshness.AsOf, err)
	}
}

func newAnalyticsIntegrationRouter(tokens map[string]middleware.AuthClaims, repo analytics.ManagerLiveRepository) http.Handler {
	return analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: tokens},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerLiveRepo:        repo,
		},
	)
}

func performAnalyticsRequest(engine http.Handler, method string, path string, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set(middleware.ActiveRoleHeaderName, "proof-only-"+token)
	}

	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)

	return response
}

type fakeActiveRoleIntrospector struct{}

func (fakeActiveRoleIntrospector) Introspect(_ context.Context, claims middleware.AuthClaims, activeRoleSessionRef string) (middleware.ActiveRoleSession, error) {
	if strings.TrimSpace(activeRoleSessionRef) == "" {
		return middleware.ActiveRoleSession{}, errors.New("missing active-role session")
	}

	if strings.Contains(strings.ToLower(activeRoleSessionRef), "revoked") {
		return middleware.ActiveRoleSession{}, errors.New("revoked active-role session")
	}

	activeRole := middleware.ActiveRoleSession{
		ActiveRoleSessionRef: activeRoleSessionRef,
		Role:                 claims.Role,
		SessionVersion:       1,
	}

	switch claims.Role {
	case middleware.RoleManager:
		activeRole.ContextType = "RESTAURANT"
		activeRole.ContextID = claims.RestaurantID
	case middleware.RoleOwner:
		activeRole.ContextType = "ORGANIZATION"
		activeRole.ContextID = claims.OrganizationID
	default:
		return middleware.ActiveRoleSession{}, errors.New("unsupported active-role")
	}

	return activeRole, nil
}

func managerClaims(restaurantID string) middleware.AuthClaims {
	return middleware.AuthClaims{
		UserID:       "manager-user-001",
		Role:         middleware.RoleManager,
		RestaurantID: restaurantID,
	}
}
