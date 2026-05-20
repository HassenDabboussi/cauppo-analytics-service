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

var _ analytics.ManagerStatsRepository = sprint32SeededManagerStatsRepo{}

func TestSprint32Task7ManagerStatsContract_ReturnsSeededChartFamilies(t *testing.T) {
	t.Parallel()

	engine := analyticsrouter.New(
		config.Config{
			ProofOnlyRESTActiveRoleEnabled:      true,
			ProofOnlyWebSocketActiveRoleEnabled: true,
		},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo:       sprint32SeededManagerStatsRepo{},
			OwnerAggregateRepo:     fakeOwnerAggregateRepo{capturedAt: time.Date(2026, time.April, 3, 16, 0, 0, 0, time.UTC)},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?period=week", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Period    string `json:"period"`
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
		Summary   struct {
			TotalRevenue      float64 `json:"totalRevenue"`
			TotalOrders       int64   `json:"totalOrders"`
			AverageOrderValue float64 `json:"averageOrderValue"`
			PeakDay           string  `json:"peakDay"`
			PeakHour          string  `json:"peakHour"`
		} `json:"summary"`
		RevenueByDay []struct {
			Date        string  `json:"date"`
			Revenue     float64 `json:"revenue"`
			OrdersCount int64   `json:"ordersCount"`
		} `json:"revenueByDay"`
		OrdersByStatus map[string]int64 `json:"ordersByStatus"`
		TopItems       []struct {
			MenuItemID         string  `json:"menuItemId"`
			Name               string  `json:"name"`
			OrderedCount       int64   `json:"orderedCount"`
			Revenue            float64 `json:"revenue"`
			PercentageOfOrders float64 `json:"percentageOfOrders"`
		} `json:"topItems"`
		TopRevenueItems []struct {
			MenuItemID string `json:"menuItemId"`
			Name       string `json:"name"`
		} `json:"topRevenueItems"`
		RevenueByCategory []struct {
			CategoryID string  `json:"categoryId"`
			Name       string  `json:"name"`
			Revenue    float64 `json:"revenue"`
			Percentage float64 `json:"percentage"`
		} `json:"revenueByCategory"`
		OrdersByHour []struct {
			Hour        string `json:"hour"`
			OrdersCount int64  `json:"ordersCount"`
		} `json:"ordersByHour"`
		PeakHours []struct {
			StartHour   string  `json:"startHour"`
			EndHour     string  `json:"endHour"`
			Revenue     float64 `json:"revenue"`
			OrdersCount int64   `json:"ordersCount"`
		} `json:"peakHours"`
		PeakDays []struct {
			Date        string  `json:"date"`
			Label       string  `json:"label"`
			Revenue     float64 `json:"revenue"`
			OrdersCount int64   `json:"ordersCount"`
		} `json:"peakDays"`
		ExtrasRevenue []struct {
			ExtraID    string  `json:"extraId"`
			Name       string  `json:"name"`
			Revenue    float64 `json:"revenue"`
			Percentage float64 `json:"percentage"`
			Quantity   int64   `json:"quantity"`
		} `json:"extrasRevenue"`
		Freshness contractFreshness `json:"freshness"`
	}

	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Period != "week" {
		t.Fatalf("period = %q, want %q", payload.Period, "week")
	}
	if payload.Summary.TotalRevenue != 12680.45 || payload.Summary.TotalOrders != 156 {
		t.Fatalf("summary = %#v, want seeded totals", payload.Summary)
	}
	if payload.Summary.PeakDay == "" || payload.Summary.PeakHour == "" {
		t.Fatalf("summary peak labels = %#v, want non-empty peak day/hour", payload.Summary)
	}
	if len(payload.RevenueByDay) == 0 || payload.RevenueByDay[0].Date == "" {
		t.Fatalf("revenueByDay = %#v, want seeded day series", payload.RevenueByDay)
	}
	if payload.OrdersByStatus["SERVED"] == 0 {
		t.Fatalf("ordersByStatus = %#v, want served counts", payload.OrdersByStatus)
	}
	if len(payload.TopItems) == 0 || payload.TopItems[0].MenuItemID == "" {
		t.Fatalf("topItems = %#v, want seeded item rankings", payload.TopItems)
	}
	if len(payload.TopRevenueItems) == 0 || payload.TopRevenueItems[0].MenuItemID == "" {
		t.Fatalf("topRevenueItems = %#v, want seeded revenue rankings", payload.TopRevenueItems)
	}
	if len(payload.RevenueByCategory) == 0 || payload.RevenueByCategory[0].CategoryID == "" {
		t.Fatalf("revenueByCategory = %#v, want seeded category chart", payload.RevenueByCategory)
	}
	if len(payload.OrdersByHour) == 0 || payload.OrdersByHour[0].Hour == "" {
		t.Fatalf("ordersByHour = %#v, want seeded hourly chart", payload.OrdersByHour)
	}
	if len(payload.PeakHours) == 0 || payload.PeakHours[0].StartHour == "" {
		t.Fatalf("peakHours = %#v, want seeded peak hour list", payload.PeakHours)
	}
	if len(payload.PeakDays) == 0 || payload.PeakDays[0].Label == "" {
		t.Fatalf("peakDays = %#v, want seeded peak day list", payload.PeakDays)
	}
	if len(payload.ExtrasRevenue) == 0 || payload.ExtrasRevenue[0].ExtraID == "" {
		t.Fatalf("extrasRevenue = %#v, want seeded extra revenue chart", payload.ExtrasRevenue)
	}
	assertFreshnessContract(t, payload.Freshness)
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestSprint32Task7ManagerStatsContract_CustomRangeValidation(t *testing.T) {
	t.Parallel()

	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?startDate=2026-05-18&endDate=2026-05-11", "manager-token")
	assertErrorResponseCode(t, response, http.StatusBadRequest, "INVALID_DATE_RANGE")
}

type sprint32SeededManagerStatsRepo struct{}

func (sprint32SeededManagerStatsRepo) GetStats(_ context.Context, restaurantID, period, startDate, endDate string) (analytics.StatsResult, time.Time, error) {
	if restaurantID != "rest-001" {
		return analytics.StatsResult{Period: period, StartDate: startDate, EndDate: endDate}, time.Time{}, nil
	}

	return analytics.StatsResult{
		Period:            period,
		StartDate:         startDate,
		EndDate:           endDate,
		TotalRevenue:      12680.45,
		OrdersCount:       156,
		ServedCount:       118,
		CancelledCount:    4,
		AverageOrderValue: 81.28,
		PeakDay:           "Thu May 15",
		PeakHour:          "12 PM - 1 PM",
		RevenueByDay: []analytics.StatsRevenueByDayPoint{
			{Date: "2026-05-12", Revenue: 9200, OrdersCount: 98},
			{Date: "2026-05-13", Revenue: 10400, OrdersCount: 110},
		},
		OrdersByStatus: map[string]int64{
			"SERVED":    118,
			"PAID":      91,
			"CANCELLED": 4,
		},
		TopItems: []analytics.StatsTopItem{
			{
				MenuItemID:         "item-001",
				Name:               "Truffle Mushroom Risotto",
				OrderedCount:       28,
				Revenue:            840,
				PercentageOfOrders: 17.95,
			},
		},
		TopRevenueItems: []analytics.StatsTopItem{
			{
				MenuItemID:         "item-002",
				Name:               "Grilled Salmon",
				OrderedCount:       24,
				Revenue:            768,
				PercentageOfOrders: 15.38,
			},
		},
		RevenueByCategory: []analytics.StatsRevenueByCategoryPoint{
			{
				CategoryID: "cat-main",
				Name:       "Main Courses",
				Revenue:    6123,
				Percentage: 48.3,
			},
		},
		OrdersByHour: []analytics.StatsOrdersByHourPoint{
			{Hour: "12 PM", OrdersCount: 28},
			{Hour: "1 PM", OrdersCount: 24},
		},
		PeakHours: []analytics.StatsPeakHourPoint{
			{StartHour: "12 PM", EndHour: "1 PM", Revenue: 2565.3, OrdersCount: 28},
		},
		PeakDays: []analytics.StatsPeakDayPoint{
			{Date: "2026-05-15", Label: "Thu May 15", Revenue: 12900, OrdersCount: 132},
		},
		ExtrasRevenue: []analytics.StatsExtraRevenuePoint{
			{ExtraID: "extra-001", Name: "Extra Cheese", Revenue: 612.3, Percentage: 24.2, Quantity: 41},
		},
	}, time.Date(2026, time.May, 18, 9, 30, 0, 0, time.UTC), nil
}
