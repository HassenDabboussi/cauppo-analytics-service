package contract_test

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

var _ analytics.ManagerLiveRepository = sprint32RichManagerLiveRepo{}
var _ analytics.ManagerRollupRepository = sprint32YesterdayRollupRepo{}

func TestSprint32Task6ManagerOverviewContract_ReturnsSeededOperationalSections(t *testing.T) {
	t.Parallel()

	capturedAt := time.Date(2026, time.May, 18, 12, 45, 0, 0, time.UTC)

	engine := analyticsrouter.New(
		config.Config{
			ProofOnlyRESTActiveRoleEnabled:      true,
			ProofOnlyWebSocketActiveRoleEnabled: true,
		},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerLiveRepo:        sprint32RichManagerLiveRepo{capturedAt: capturedAt},
			ManagerRollupRepo:      sprint32YesterdayRollupRepo{},
			OwnerAggregateRepo:     fakeOwnerAggregateRepo{capturedAt: capturedAt},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		RestaurantName         string               `json:"restaurantName"`
		TodayRevenue           float64              `json:"todayRevenue"`
		TodayOrdersCount       int64                `json:"todayOrdersCount"`
		ActiveOrdersCount      int64                `json:"activeOrdersCount"`
		ServedOrdersCount      int64                `json:"servedOrdersCount"`
		PaidOrdersCount        int64                `json:"paidOrdersCount"`
		CancelledOrdersCount   int64                `json:"cancelledOrdersCount"`
		RevenueDelta           sprint32DeltaPayload `json:"revenueDelta"`
		OrdersDelta            sprint32DeltaPayload `json:"ordersDelta"`
		AverageOrderValueDelta sprint32DeltaPayload `json:"averageOrderValueDelta"`
		RecentOrders           []struct {
			ID         string `json:"id"`
			GuestCount int64  `json:"guestCount"`
		} `json:"recentOrders"`
		PopularItems []struct {
			Name         string  `json:"name"`
			OrderedCount int64   `json:"orderedCount"`
			Revenue      float64 `json:"revenue"`
		} `json:"popularItems"`
		RevenueTrend []struct {
			BucketStart string  `json:"bucketStart"`
			Label       string  `json:"label"`
			Revenue     float64 `json:"revenue"`
			OrdersCount int64   `json:"ordersCount"`
		} `json:"revenueTrend"`
		Freshness contractFreshness `json:"freshness"`
	}

	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.RestaurantName != "Olive Terrace" {
		t.Fatalf("restaurantName = %q, want %q", payload.RestaurantName, "Olive Terrace")
	}
	if payload.TodayRevenue != 12680.45 {
		t.Fatalf("todayRevenue = %.2f, want %.2f", payload.TodayRevenue, 12680.45)
	}
	if payload.TodayOrdersCount != 156 {
		t.Fatalf("todayOrdersCount = %d, want %d", payload.TodayOrdersCount, 156)
	}
	if payload.ActiveOrdersCount != 23 {
		t.Fatalf("activeOrdersCount = %d, want %d", payload.ActiveOrdersCount, 23)
	}
	if payload.ServedOrdersCount != 118 {
		t.Fatalf("servedOrdersCount = %d, want %d", payload.ServedOrdersCount, 118)
	}
	if payload.PaidOrdersCount != 91 {
		t.Fatalf("paidOrdersCount = %d, want %d", payload.PaidOrdersCount, 91)
	}
	if payload.CancelledOrdersCount != 4 {
		t.Fatalf("cancelledOrdersCount = %d, want %d", payload.CancelledOrdersCount, 4)
	}

	if len(payload.RecentOrders) == 0 {
		t.Fatal("recentOrders is empty, want seeded operational orders")
	}
	if payload.RecentOrders[0].ID == "" || payload.RecentOrders[0].GuestCount == 0 {
		t.Fatalf("recentOrders[0] = %#v, want id and guestCount", payload.RecentOrders[0])
	}

	if len(payload.PopularItems) == 0 {
		t.Fatal("popularItems is empty, want seeded popular items")
	}
	if payload.PopularItems[0].Name == "" || payload.PopularItems[0].OrderedCount == 0 {
		t.Fatalf("popularItems[0] = %#v, want name and orderedCount", payload.PopularItems[0])
	}

	if len(payload.RevenueTrend) < 3 {
		t.Fatalf("revenueTrend length = %d, want at least 3 hourly buckets", len(payload.RevenueTrend))
	}
	if payload.RevenueTrend[0].BucketStart == "" || payload.RevenueTrend[0].Label == "" {
		t.Fatalf("revenueTrend[0] = %#v, want bucket metadata", payload.RevenueTrend[0])
	}

	if payload.RevenueDelta.Direction != "up" || payload.RevenueDelta.ComparisonLabel != "vs yesterday" {
		t.Fatalf("revenueDelta = %#v, want upward delta vs yesterday", payload.RevenueDelta)
	}
	if payload.OrdersDelta.Direction != "up" || payload.OrdersDelta.ComparisonLabel != "vs yesterday" {
		t.Fatalf("ordersDelta = %#v, want upward delta vs yesterday", payload.OrdersDelta)
	}
	if payload.AverageOrderValueDelta.ComparisonLabel != "vs yesterday" {
		t.Fatalf("averageOrderValueDelta = %#v, want comparison label", payload.AverageOrderValueDelta)
	}

	assertFreshnessContract(t, payload.Freshness)
	if payload.Freshness.Source != "redis" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "redis")
	}
}

type sprint32RichManagerLiveRepo struct {
	capturedAt time.Time
}

func (repo sprint32RichManagerLiveRepo) GetTodayOverview(_ context.Context, restaurantID, date string) (analytics.LiveOverview, bool, error) {
	if restaurantID != "rest-001" {
		return analytics.LiveOverview{}, false, nil
	}

	return analytics.LiveOverview{
		Date:              date,
		RestaurantID:      restaurantID,
		RestaurantName:    "Olive Terrace",
		TodayRevenue:      12680.45,
		TodayOrdersCount:  156,
		TodayAverageOrder: 81.28,
		ActiveOrdersCount: 23,
		ServedOrdersCount: 118,
		PaidOrdersCount:   91,
		CancelledCount:    4,
		RecentOrders: []analytics.LiveRecentOrder{
			{
				ID:          "ORD-1048",
				TableNumber: "12",
				TotalPrice:  128.50,
				Status:      "PREPARING",
				ItemCount:   3,
				GuestCount:  4,
				CreatedAt:   "2026-05-18T12:45:00Z",
			},
		},
		PopularItems: []analytics.LivePopularItem{
			{
				MenuItemID:   "item-001",
				Name:         "Truffle Mushroom Risotto",
				OrderedCount: 28,
				Revenue:      840.0,
			},
		},
		RevenueTrend: []analytics.LiveRevenueTrendPoint{
			{BucketStart: "12:00", Label: "12 PM", Revenue: 820.0, OrdersCount: 10},
			{BucketStart: "13:00", Label: "1 PM", Revenue: 1100.0, OrdersCount: 14},
			{BucketStart: "14:00", Label: "2 PM", Revenue: 1425.0, OrdersCount: 17},
		},
		CapturedAt: repo.capturedAt,
	}, true, nil
}

type sprint32YesterdayRollupRepo struct{}

func (sprint32YesterdayRollupRepo) GetDailyRollup(_ context.Context, restaurantID, date string) (analytics.DailyRollup, bool, error) {
	if restaurantID != "rest-001" {
		return analytics.DailyRollup{}, false, nil
	}

	return analytics.DailyRollup{
		RestaurantID:      restaurantID,
		Date:              date,
		TotalRevenue:      10690.0,
		OrdersCount:       139,
		AverageOrderValue: 76.91,
		UpdatedAt:         time.Date(2026, time.May, 17, 23, 59, 59, 0, time.UTC),
	}, true, nil
}

type sprint32DeltaPayload struct {
	Value           float64  `json:"value"`
	Percentage      *float64 `json:"percentage"`
	Direction       string   `json:"direction"`
	ComparisonLabel string   `json:"comparisonLabel"`
}
