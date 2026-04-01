package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/middleware"
)

var _ analytics.ManagerLiveRepository = noDataLiveRepo{}

type noDataLiveRepo struct{}

func (noDataLiveRepo) GetTodayOverview(_ context.Context, _ string, _ string) (analytics.LiveOverview, bool, error) {
	return analytics.LiveOverview{}, false, nil
}

type zeroDataOverviewResponse struct {
	TodayRevenue     float64           `json:"todayRevenue"`
	TodayOrdersCount int64             `json:"todayOrdersCount"`
	RecentOrders     []json.RawMessage `json:"recentOrders"`
	PopularItems     []json.RawMessage `json:"popularItems"`
	Freshness        overviewStatus    `json:"freshness"`
}

func TestManagerAnalyticsOverview_NoDataYet_ReturnsZeroesWithFreshStatus(t *testing.T) {
	engine := newAnalyticsIntegrationRouter(
		map[string]middleware.AuthClaims{
			"manager-token": managerClaims("new-restaurant"),
		},
		noDataLiveRepo{},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload zeroDataOverviewResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.TodayRevenue != 0 {
		t.Fatalf("todayRevenue = %.2f, want 0", payload.TodayRevenue)
	}

	if payload.TodayOrdersCount != 0 {
		t.Fatalf("todayOrdersCount = %d, want 0", payload.TodayOrdersCount)
	}

	if payload.RecentOrders == nil {
		t.Fatal("recentOrders = null, want empty array")
	}

	if len(payload.RecentOrders) != 0 {
		t.Fatalf("recentOrders length = %d, want 0", len(payload.RecentOrders))
	}

	if payload.PopularItems == nil {
		t.Fatal("popularItems = null, want empty array")
	}

	if len(payload.PopularItems) != 0 {
		t.Fatalf("popularItems length = %d, want 0", len(payload.PopularItems))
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
}
