package contract_test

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

var _ analytics.OwnerAggregateRepository = fakeOwnerAggregateRepo{}

func TestManagerAnalyticsOverview_AuthorizedRequest_ReturnsContractCompliantShape(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")

	assertContractSuccessResponse(t, response, []string{
		"date",
		"restaurantId",
		"restaurantName",
		"todayRevenue",
		"todayOrdersCount",
		"todayAverageOrderValue",
		"activeOrdersCount",
		"servedOrdersCount",
		"paidOrdersCount",
		"cancelledOrdersCount",
		"revenueDelta",
		"ordersDelta",
		"averageOrderValueDelta",
		"recentOrders",
		"popularItems",
		"revenueTrend",
		"freshness",
	})
	payload := decodeResponsePayload(t, response)
	assertJSONObjectFields(t, payload["revenueDelta"], []string{
		"value",
		"percentage",
		"direction",
		"comparisonLabel",
	})
	assertJSONObjectFields(t, payload["ordersDelta"], []string{
		"value",
		"percentage",
		"direction",
		"comparisonLabel",
	})
	assertJSONObjectFields(t, payload["averageOrderValueDelta"], []string{
		"value",
		"percentage",
		"direction",
		"comparisonLabel",
	})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestManagerAnalyticsStats_AuthorizedRequest_ReturnsContractCompliantShape(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?period=week", "manager-token")

	assertContractSuccessResponse(t, response, []string{
		"period",
		"startDate",
		"endDate",
		"summary",
		"revenueByDay",
		"ordersByStatus",
		"topItems",
		"topRevenueItems",
		"revenueByCategory",
		"ordersByHour",
		"peakHours",
		"peakDays",
		"extrasRevenue",
		"freshness",
	})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestOwnerAnalyticsOverview_AuthorizedRequest_ReturnsContractCompliantShape(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token")

	assertContractSuccessResponse(t, response, []string{
		"date",
		"organizationId",
		"organizationName",
		"totalRestaurants",
		"activeRestaurants",
		"aggregated",
		"byRestaurant",
		"recentActivity",
		"freshness",
	})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestOwnerAnalyticsStats_AuthorizedRequest_ReturnsContractCompliantShape(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/stats?period=week", "owner-token")

	assertContractSuccessResponse(t, response, []string{
		"period",
		"startDate",
		"endDate",
		"organizationId",
		"organizationName",
		"aggregated",
		"performanceHighlights",
		"revenueTrend",
		"byRestaurant",
		"trends",
		"freshness",
	})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestAnalyticsEndpoints_MissingAuth_Returns401(t *testing.T) {
	engine := newAnalyticsContractRouter(nil)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "")

	assertErrorResponseCode(t, response, http.StatusUnauthorized, "UNAUTHORIZED")
}

func TestManagerToken_OwnerEndpoint_Returns403(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "manager-token")

	assertErrorResponseCode(t, response, http.StatusForbidden, "FORBIDDEN")
}

func TestOwnerToken_ManagerEndpoint_Returns403(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "owner-token")

	assertErrorResponseCode(t, response, http.StatusForbidden, "FORBIDDEN")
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

type contractFreshness struct {
	Status string `json:"status"`
	AsOf   string `json:"asOf"`
	Source string `json:"source"`
}

func newAnalyticsContractRouter(tokens map[string]middleware.AuthClaims) http.Handler {
	return newAnalyticsContractRouterWithConfig(
		config.Config{
			ProofOnlyRESTActiveRoleEnabled:      true,
			ProofOnlyWebSocketActiveRoleEnabled: true,
		},
		tokens,
	)
}

func newAnalyticsContractRouterWithConfig(cfg config.Config, tokens map[string]middleware.AuthClaims) http.Handler {
	return analyticsrouter.New(
		cfg,
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: tokens},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     fakeOwnerAggregateRepo{capturedAt: time.Date(2026, time.April, 3, 16, 0, 0, 0, time.UTC)},
		},
	)
}

type fakeActiveRoleIntrospector struct{}

type fakeRevokedActiveRoleError struct{}

func (fakeRevokedActiveRoleError) Error() string {
	return "active-role session no longer active"
}

func (fakeRevokedActiveRoleError) Unwrap() error {
	return middleware.ErrActiveRoleRevoked
}

func (fakeActiveRoleIntrospector) Introspect(_ context.Context, claims middleware.AuthClaims, activeRoleSessionRef string) (middleware.ActiveRoleSession, error) {
	finalSessions := map[string]middleware.ActiveRoleSession{
		"analytics-session-ref-manager-final": {
			ActiveRoleSessionRef: "analytics-session-ref-manager-final",
			Role:                 middleware.RoleManager,
			ContextType:          "RESTAURANT",
			ContextID:            "rest-001",
			SessionVersion:       1,
		},
		"analytics-session-ref-owner-final": {
			ActiveRoleSessionRef: "analytics-session-ref-owner-final",
			Role:                 middleware.RoleOwner,
			ContextType:          "ORGANIZATION",
			ContextID:            "org-001",
			SessionVersion:       1,
		},
	}
	if strings.TrimSpace(activeRoleSessionRef) == "" {
		return middleware.ActiveRoleSession{}, errors.New("missing active-role session")
	}

	if strings.TrimSpace(activeRoleSessionRef) == "analytics-session-ref-manager-final-terminated" {
		return middleware.ActiveRoleSession{}, fakeRevokedActiveRoleError{}
	}

	if strings.Contains(strings.ToLower(activeRoleSessionRef), "revoked") {
		return middleware.ActiveRoleSession{}, errors.New("revoked active-role session")
	}
	if session, ok := finalSessions[strings.TrimSpace(activeRoleSessionRef)]; ok {
		return session, nil
	}

	activeRole := middleware.ActiveRoleSession{
		ActiveRoleSessionRef: activeRoleSessionRef,
		Role:                 claims.Role,
		SessionVersion:       1,
	}

	if strings.Contains(strings.ToLower(activeRoleSessionRef), "role-mismatch-owner") {
		activeRole.Role = middleware.RoleOwner
		activeRole.ContextType = "ORGANIZATION"
		activeRole.ContextID = "org-001"
		return activeRole, nil
	}

	if strings.Contains(strings.ToLower(activeRoleSessionRef), "context-mismatch-rest-999") {
		activeRole.Role = middleware.RoleManager
		activeRole.ContextType = "RESTAURANT"
		activeRole.ContextID = "rest-999"
		return activeRole, nil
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

type fakeOwnerAggregateRepo struct {
	capturedAt time.Time
}

func (repo fakeOwnerAggregateRepo) GetOrgOverview(_ context.Context, organizationID, date string) (analytics.OrgOverview, bool, error) {
	if organizationID != "org-001" {
		return analytics.OrgOverview{}, false, nil
	}

	return analytics.OrgOverview{
		Date:              date,
		OrganizationID:    organizationID,
		TotalRestaurants:  2,
		ActiveRestaurants: 2,
		Aggregated: analytics.OrgAggregatedMetrics{
			TodayRevenue:      3000.00,
			TodayOrdersCount:  68,
			TodayAverageOrder: 44.12,
			ActiveOrdersCount: 5,
			ServedOrdersCount: 61,
			TotalStaff:        20,
			RevenueTrend: []analytics.RevenueTrendPoint{
				{Date: date, Revenue: 3000.00},
			},
		},
		ByRestaurant: []analytics.RestaurantSummary{
			{
				RestaurantID:      "rest-001",
				Name:              "North Branch",
				TodayRevenue:      1750.00,
				TodayOrdersCount:  40,
				ActiveOrdersCount: 3,
				AverageRating:     4.7,
			},
			{
				RestaurantID:      "rest-002",
				Name:              "South Branch",
				TodayRevenue:      1250.00,
				TodayOrdersCount:  28,
				ActiveOrdersCount: 2,
				AverageRating:     4.3,
			},
		},
		CapturedAt: repo.capturedAt,
	}, true, nil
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

func assertContractSuccessResponse(t *testing.T, response *httptest.ResponseRecorder, requiredFields []string) {
	t.Helper()

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	payload := decodeResponsePayload(t, response)
	for _, field := range requiredFields {
		if _, ok := payload[field]; !ok {
			t.Fatalf("missing top-level field %q; body = %s", field, response.Body.String())
		}
	}
}

func assertErrorResponseCode(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	if response.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, wantStatus, response.Body.String())
	}

	payload := decodeResponsePayload(t, response)
	errorRaw, ok := payload["error"]
	if !ok {
		t.Fatalf("missing error object; body = %s", response.Body.String())
	}

	var apiError struct {
		Code    string            `json:"code"`
		Details []json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(errorRaw, &apiError); err != nil {
		t.Fatalf("decode error object: %v; body = %s", err, response.Body.String())
	}

	if apiError.Code != wantCode {
		t.Fatalf("error.code = %q, want %q; body = %s", apiError.Code, wantCode, response.Body.String())
	}
	if apiError.Details == nil {
		t.Fatalf("error.details is null or missing; body = %s", response.Body.String())
	}
}

func decodeResponsePayload(t *testing.T, response *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON response: %v; body = %s", err, response.Body.String())
	}

	return payload
}

func decodeFreshnessPayload(t *testing.T, response *httptest.ResponseRecorder) contractFreshness {
	t.Helper()

	payload := decodeResponsePayload(t, response)
	freshnessRaw, ok := payload["freshness"]
	if !ok {
		t.Fatalf("missing freshness object; body = %s", response.Body.String())
	}

	var freshness contractFreshness
	if err := json.Unmarshal(freshnessRaw, &freshness); err != nil {
		t.Fatalf("decode freshness object: %v; body = %s", err, response.Body.String())
	}

	return freshness
}

func assertFreshnessContract(t *testing.T, freshness contractFreshness) {
	t.Helper()

	allowedStatuses := map[string]struct{}{
		"fresh":       {},
		"stale":       {},
		"unavailable": {},
	}
	if _, ok := allowedStatuses[freshness.Status]; !ok {
		t.Fatalf("freshness.status = %q, want one of fresh|stale|unavailable", freshness.Status)
	}

	if freshness.AsOf == "" {
		t.Fatal("freshness.asOf is empty")
	}
	if _, err := time.Parse(time.RFC3339, freshness.AsOf); err != nil {
		t.Fatalf("freshness.asOf = %q, want RFC3339: %v", freshness.AsOf, err)
	}

	allowedSources := map[string]struct{}{
		"redis":   {},
		"rollup":  {},
		"replica": {},
	}
	if _, ok := allowedSources[freshness.Source]; !ok {
		t.Fatalf("freshness.source = %q, want one of redis|rollup|replica", freshness.Source)
	}
}

func managerClaims(restaurantID string) middleware.AuthClaims {
	return middleware.AuthClaims{
		UserID:       "manager-user-001",
		Role:         middleware.RoleManager,
		ContextType:  "RESTAURANT",
		ContextID:    restaurantID,
		RestaurantID: restaurantID,
	}
}

func ownerClaims(organizationID string) middleware.AuthClaims {
	return middleware.AuthClaims{
		UserID:         "owner-user-001",
		Role:           middleware.RoleOwner,
		ContextType:    "ORGANIZATION",
		ContextID:      organizationID,
		OrganizationID: organizationID,
	}
}
