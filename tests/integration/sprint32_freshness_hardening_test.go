package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

type redisUnavailableLiveRepo struct{}

func (redisUnavailableLiveRepo) GetTodayOverview(context.Context, string, string) (analytics.LiveOverview, bool, error) {
	return analytics.LiveOverview{}, false, errors.New("redis unavailable")
}

type replicaLagStatsRepo struct {
	asOf  time.Time
	stats analytics.StatsResult
}

func (repo replicaLagStatsRepo) GetStats(context.Context, string, string, string, string) (analytics.StatsResult, time.Time, error) {
	return repo.stats, repo.asOf, nil
}

type replicaLagOwnerAggregateRepo struct {
	asOf time.Time
}

func (repo replicaLagOwnerAggregateRepo) GetOrgOverview(_ context.Context, organizationID, date string) (analytics.OrgOverview, bool, error) {
	if organizationID != "org-replica-lag" {
		return analytics.OrgOverview{}, false, nil
	}

	return analytics.OrgOverview{
		Date:              date,
		OrganizationID:    organizationID,
		TotalRestaurants:  1,
		ActiveRestaurants: 1,
		Aggregated: analytics.OrgAggregatedMetrics{
			TodayRevenue:      812.40,
			TodayOrdersCount:  23,
			TodayAverageOrder: 35.32,
		},
		ByRestaurant: []analytics.RestaurantSummary{
			{
				RestaurantID:      "rest-replica-lag-001",
				Name:              "Replica Terrace",
				TodayRevenue:      812.40,
				TodayOrdersCount:  23,
				ActiveOrdersCount: 2,
				ActiveStaffCount:  7,
				AverageRating:     4.7,
			},
		},
		CapturedAt: repo.asOf,
	}, true, nil
}

func TestSprint32ManagerOverview_RedisOutageWithoutRollup_IsUnavailableInsteadOfFakeFreshZeroes(t *testing.T) {
	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-outage-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerLiveRepo:        redisUnavailableLiveRepo{},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		TodayRevenue     float64        `json:"todayRevenue"`
		TodayOrdersCount int64          `json:"todayOrdersCount"`
		Freshness        overviewStatus `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.TodayRevenue != 0 || payload.TodayOrdersCount != 0 {
		t.Fatalf("payload = %#v, want zero snapshot when fallback is unavailable", payload)
	}
	if payload.Freshness.Status != "unavailable" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "unavailable")
	}
	if payload.Freshness.Source != "rollup" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "rollup")
	}
}

func TestSprint32ManagerStats_ReplicaLagTurnsFreshnessStale(t *testing.T) {
	replicaAsOf := time.Now().UTC().Add(-31 * time.Minute).Truncate(time.Second)

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-replica-lag-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo: replicaLagStatsRepo{
				asOf: replicaAsOf,
				stats: analytics.StatsResult{
					Period:       "week",
					StartDate:    "2026-05-12",
					EndDate:      "2026-05-18",
					TotalRevenue: 1820.75,
					OrdersCount:  61,
					RevenueByDay: []analytics.StatsRevenueByDayPoint{{Date: "2026-05-18", Revenue: 1820.75, OrdersCount: 61}},
				},
			},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?period=week", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Freshness overviewStatus `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Freshness.Status != "stale" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "stale")
	}
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestSprint32ManagerStats_ReplicaSnapshotWithoutRangeData_IsUnavailable(t *testing.T) {
	replicaAsOf := time.Now().UTC().Truncate(time.Second)

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-replica-empty-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo: replicaLagStatsRepo{
				asOf:  replicaAsOf,
				stats: analytics.StatsResult{Period: "week", StartDate: "2026-05-12", EndDate: "2026-05-18"},
			},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?period=week", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Freshness overviewStatus `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Freshness.Status != "unavailable" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "unavailable")
	}
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestSprint32OwnerOverview_ReplicaLagTurnsFreshnessStale(t *testing.T) {
	replicaAsOf := time.Now().UTC().Add(-28 * time.Minute).Truncate(time.Second)

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"owner-token": ownerClaims("org-replica-lag")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     replicaLagOwnerAggregateRepo{asOf: replicaAsOf},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Freshness overviewStatus `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode owner overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.Freshness.Status != "stale" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "stale")
	}
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestSprint32OwnerRestaurantStats_ReplicaLagTurnsFreshnessStale(t *testing.T) {
	replicaAsOf := time.Now().UTC().Add(-25 * time.Minute).Truncate(time.Second)

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"owner-token": ownerClaims("org-replica-lag")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     replicaLagOwnerAggregateRepo{asOf: replicaAsOf},
			ManagerStatsRepo: replicaLagStatsRepo{
				asOf: replicaAsOf,
				stats: analytics.StatsResult{
					Period:       "today",
					StartDate:    "2026-05-18",
					EndDate:      "2026-05-18",
					TotalRevenue: 812.40,
					OrdersCount:  23,
					RevenueByDay: []analytics.StatsRevenueByDayPoint{{Date: "2026-05-18", Revenue: 812.40, OrdersCount: 23}},
				},
			},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/restaurants/rest-replica-lag-001/analytics?period=today", "owner-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Freshness overviewStatus `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode owner restaurant stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Freshness.Status != "stale" {
		t.Fatalf("freshness.status = %q, want %q", payload.Freshness.Status, "stale")
	}
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}
