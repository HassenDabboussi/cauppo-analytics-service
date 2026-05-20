package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

var _ analytics.OwnerAggregateRepository = fakeOwnerAggregateRepo{}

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
			TodayRevenue: 3000.00,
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
				AverageRating:     4.5,
			},
		},
		CapturedAt: repo.capturedAt,
	}, true, nil
}

type ownerOverviewResponse struct {
	TotalRestaurants  int                       `json:"totalRestaurants"`
	ActiveRestaurants int                       `json:"activeRestaurants"`
	Aggregated        ownerAggregatedResponse   `json:"aggregated"`
	ByRestaurant      []ownerRestaurantResponse `json:"byRestaurant"`
	Freshness         overviewStatus            `json:"freshness"`
}

type ownerAggregatedResponse struct {
	TodayRevenue float64 `json:"todayRevenue"`
}

type ownerRestaurantResponse struct {
	RestaurantID string `json:"restaurantId"`
}

func TestOwnerAnalyticsOverview_OrganizationScopedAggregatesExcludeOtherOrganizations(t *testing.T) {
	engine := newOwnerAnalyticsIntegrationRouter(
		map[string]middleware.AuthClaims{
			"owner-token": ownerClaims("org-001"),
		},
		fakeOwnerAggregateRepo{capturedAt: time.Now().UTC()},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload ownerOverviewResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode owner overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.TotalRestaurants != 2 {
		t.Fatalf("totalRestaurants = %d, want %d", payload.TotalRestaurants, 2)
	}

	if payload.ActiveRestaurants != 2 {
		t.Fatalf("activeRestaurants = %d, want %d", payload.ActiveRestaurants, 2)
	}

	if len(payload.ByRestaurant) != 2 {
		t.Fatalf("len(byRestaurant) = %d, want %d", len(payload.ByRestaurant), 2)
	}

	if payload.Aggregated.TodayRevenue != 3000.00 {
		t.Fatalf("aggregated.todayRevenue = %.2f, want %.2f", payload.Aggregated.TodayRevenue, 3000.00)
	}

	if payload.Freshness.Status != "fresh" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "fresh")
	}

	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestOwnerAnalyticsOverview_DoesNotLeakCrossOrgData(t *testing.T) {
	engine := newOwnerAnalyticsIntegrationRouter(
		map[string]middleware.AuthClaims{
			"owner-token": ownerClaims("org-002"),
		},
		fakeOwnerAggregateRepo{capturedAt: time.Now().UTC()},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload ownerOverviewResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode owner overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.TotalRestaurants != 0 {
		t.Fatalf("totalRestaurants = %d, want %d", payload.TotalRestaurants, 0)
	}

	if len(payload.ByRestaurant) != 0 {
		t.Fatalf("len(byRestaurant) = %d, want %d", len(payload.ByRestaurant), 0)
	}
}

func newOwnerAnalyticsIntegrationRouter(tokens map[string]middleware.AuthClaims, repo analytics.OwnerAggregateRepository) http.Handler {
	return analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: tokens},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     repo,
		},
	)
}

func ownerClaims(organizationID string) middleware.AuthClaims {
	return middleware.AuthClaims{
		UserID:         "owner-user-001",
		Role:           middleware.RoleOwner,
		OrganizationID: organizationID,
	}
}
