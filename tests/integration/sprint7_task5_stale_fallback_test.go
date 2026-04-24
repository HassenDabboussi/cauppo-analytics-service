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

var _ analytics.ManagerRollupRepository = fakeDailyRollupRepo{}

type fakeDailyRollupRepo struct {
	updatedAt time.Time
}

func (repo fakeDailyRollupRepo) GetDailyRollup(_ context.Context, restaurantID, date string) (analytics.DailyRollup, bool, error) {
	today := time.Now().UTC().Format("2006-01-02")
	if restaurantID != "rest-001" || date != today {
		return analytics.DailyRollup{}, false, nil
	}

	return analytics.DailyRollup{
		RestaurantID:      restaurantID,
		Date:              date,
		TotalRevenue:      875.50,
		OrdersCount:       31,
		ServedCount:       28,
		AverageOrderValue: 28.24,
		UpdatedAt:         repo.updatedAt,
	}, true, nil
}

type staleFallbackOverviewResponse struct {
	TodayRevenue     float64        `json:"todayRevenue"`
	TodayOrdersCount int64          `json:"todayOrdersCount"`
	Freshness        overviewStatus `json:"freshness"`
}

func TestManagerAnalyticsOverview_RedisUnavailable_FallsBackToRollupWithStaleStatus(t *testing.T) {
	rollupUpdatedAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerLiveRepo:        noDataLiveRepo{},
			ManagerRollupRepo:      fakeDailyRollupRepo{updatedAt: rollupUpdatedAt},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload staleFallbackOverviewResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.TodayRevenue != 875.50 {
		t.Fatalf("todayRevenue = %.2f, want %.2f", payload.TodayRevenue, 875.50)
	}

	if payload.TodayOrdersCount != 31 {
		t.Fatalf("todayOrdersCount = %d, want %d", payload.TodayOrdersCount, 31)
	}

	if payload.Freshness.Status != "stale" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "stale")
	}

	if payload.Freshness.Source != "rollup" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "rollup")
	}

	if payload.Freshness.AsOf == "" {
		t.Fatal("freshness.asOf is empty")
	}

	asOf, err := time.Parse(time.RFC3339, payload.Freshness.AsOf)
	if err != nil {
		t.Fatalf("freshness.asOf = %q, want RFC3339: %v", payload.Freshness.AsOf, err)
	}

	if asOf.Before(rollupUpdatedAt.Add(-5*time.Second)) || asOf.After(rollupUpdatedAt.Add(5*time.Second)) {
		t.Fatalf("freshness.asOf = %s, want approximately %s", asOf.Format(time.RFC3339), rollupUpdatedAt.Format(time.RFC3339))
	}
}
