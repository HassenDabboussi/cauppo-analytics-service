//go:build compose
// +build compose

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	analyticsdb "github.com/cauppo/analytics-service/internal/db"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

func TestSprint32OwnerAnalyticsEndpoints_AggregateAliasAndRestaurantDrilldownUseReplicaData(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t, "up", "-d", "--wait", "--wait-timeout", "60", "postgres", "analytics-service-db-init")

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()
	replicaPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL"])
	defer replicaPool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)
	sprint32TruncateAnalyticsTables(t, ctx, replicaPool)

	writeRepo := analytics.NewPgxProjectionWriteRepository(primaryPool)
	now := time.Date(2026, time.May, 18, 12, 0, 0, 0, time.UTC)

	for _, record := range []analytics.RestaurantProjectionRecord{
		{
			RestaurantID:   "rest-owner-001",
			OrganizationID: "org-owner-001",
			Name:           "North Branch",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "WAITER",
			IsActive:       true,
			LastEventID:    "evt-rest-owner-001",
		},
		{
			RestaurantID:   "rest-owner-002",
			OrganizationID: "org-owner-001",
			Name:           "South Branch",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "SELF_SERVICE",
			IsActive:       true,
			LastEventID:    "evt-rest-owner-002",
		},
		{
			RestaurantID:   "rest-owner-900",
			OrganizationID: "org-owner-900",
			Name:           "Other Org Branch",
			Timezone:       "Africa/Tunis",
			ServiceMode:    "WAITER",
			IsActive:       true,
			LastEventID:    "evt-rest-owner-900",
		},
	} {
		if err := writeRepo.UpsertRestaurantProjection(ctx, record); err != nil {
			t.Fatalf("seed restaurant %s: %v", record.RestaurantID, err)
		}
	}

	for _, record := range []analytics.StaffProjectionRecord{
		{StaffAssignmentID: "staff-owner-001", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-001", UserID: "u1", FullName: "North Manager", Role: "manager", EmploymentStatus: "active", IsActive: true},
		{StaffAssignmentID: "staff-owner-002", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-001", UserID: "u2", FullName: "North Server", Role: "staff", EmploymentStatus: "active", IsActive: true},
		{StaffAssignmentID: "staff-owner-003", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-002", UserID: "u3", FullName: "South Chef", Role: "staff", EmploymentStatus: "active", IsActive: true},
		{StaffAssignmentID: "staff-owner-900", OrganizationID: "org-owner-900", RestaurantID: "rest-owner-900", UserID: "u9", FullName: "Other Org", Role: "manager", EmploymentStatus: "active", IsActive: true},
	} {
		if err := writeRepo.UpsertStaffProjection(ctx, record); err != nil {
			t.Fatalf("seed staff %s: %v", record.StaffAssignmentID, err)
		}
	}

	for _, record := range []analytics.DailyRollupWriteRecord{
		{
			RestaurantID:      "rest-owner-001",
			OrganizationID:    "org-owner-001",
			Date:              "2026-05-18",
			RestaurantName:    "North Branch",
			Timezone:          "Africa/Tunis",
			ServiceMode:       "WAITER",
			TotalRevenue:      1420.50,
			OrdersCount:       18,
			ServedCount:       15,
			CancelledCount:    1,
			AverageOrderValue: 78.92,
		},
		{
			RestaurantID:      "rest-owner-002",
			OrganizationID:    "org-owner-001",
			Date:              "2026-05-18",
			RestaurantName:    "South Branch",
			Timezone:          "Africa/Tunis",
			ServiceMode:       "SELF_SERVICE",
			TotalRevenue:      980.25,
			OrdersCount:       12,
			ServedCount:       10,
			CancelledCount:    1,
			AverageOrderValue: 81.69,
		},
		{
			RestaurantID:      "rest-owner-900",
			OrganizationID:    "org-owner-900",
			Date:              "2026-05-18",
			RestaurantName:    "Other Org Branch",
			Timezone:          "Africa/Tunis",
			ServiceMode:       "WAITER",
			TotalRevenue:      999.99,
			OrdersCount:       9,
			ServedCount:       8,
			CancelledCount:    0,
			AverageOrderValue: 111.11,
		},
	} {
		if err := writeRepo.UpsertDailyRollup(ctx, record); err != nil {
			t.Fatalf("seed daily rollup %s: %v", record.RestaurantID, err)
		}
	}

	for _, record := range []analytics.HourlyRollupWriteRecord{
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", Date: "2026-05-18", Hour: 12, Revenue: 530, OrdersCount: 6, ActiveOrdersCount: 2, ServedOrdersCount: 5, CancelledOrdersCount: 0},
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", Date: "2026-05-18", Hour: 13, Revenue: 740.5, OrdersCount: 9, ActiveOrdersCount: 3, ServedOrdersCount: 7, CancelledOrdersCount: 1},
		{RestaurantID: "rest-owner-002", OrganizationID: "org-owner-001", Date: "2026-05-18", Hour: 19, Revenue: 980.25, OrdersCount: 12, ActiveOrdersCount: 4, ServedOrdersCount: 10, CancelledOrdersCount: 1},
	} {
		if err := writeRepo.UpsertHourlyRollup(ctx, record); err != nil {
			t.Fatalf("seed hourly rollup %s@%d: %v", record.RestaurantID, record.Hour, err)
		}
	}

	for _, record := range []analytics.ItemStatsWriteRecord{
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", MenuItemID: "item-001", MenuItemName: "Truffle Mushroom Risotto", CategoryID: "cat-main", CategoryName: "Main Courses", Date: "2026-05-18", OrderedCount: 11, Revenue: 495},
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", MenuItemID: "item-002", MenuItemName: "Grilled Salmon", CategoryID: "cat-main", CategoryName: "Main Courses", Date: "2026-05-18", OrderedCount: 8, Revenue: 420},
	} {
		if err := writeRepo.UpsertItemStats(ctx, record); err != nil {
			t.Fatalf("seed item stats %s: %v", record.MenuItemID, err)
		}
	}

	for _, record := range []analytics.CategoryRollupWriteRecord{
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", CategoryID: "cat-main", CategoryName: "Main Courses", Date: "2026-05-18", OrderedCount: 19, Revenue: 915},
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", CategoryID: "cat-drinks", CategoryName: "Drinks", Date: "2026-05-18", OrderedCount: 7, Revenue: 225},
	} {
		if err := writeRepo.UpsertCategoryRollup(ctx, record); err != nil {
			t.Fatalf("seed category rollup %s: %v", record.CategoryID, err)
		}
	}

	for _, record := range []analytics.ExtraStatsWriteRecord{
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", ExtraID: "extra-001", ExtraName: "Extra Cheese", Date: "2026-05-18", OrderedCount: 9, Revenue: 126},
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", ExtraID: "extra-002", ExtraName: "Avocado", Date: "2026-05-18", OrderedCount: 5, Revenue: 74},
	} {
		if err := writeRepo.UpsertExtraStats(ctx, record); err != nil {
			t.Fatalf("seed extra stats %s: %v", record.ExtraID, err)
		}
	}

	for _, record := range []analytics.StatusRollupWriteRecord{
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", Date: "2026-05-18", Status: "SERVED", OrdersCount: 15, Revenue: 1420.5},
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", Date: "2026-05-18", Status: "CANCELLED", OrdersCount: 1, Revenue: 0},
	} {
		if err := writeRepo.UpsertStatusRollup(ctx, record); err != nil {
			t.Fatalf("seed status rollup %s: %v", record.Status, err)
		}
	}

	for _, record := range []analytics.FeedbackDailyRollupWriteRecord{
		{RestaurantID: "rest-owner-001", OrganizationID: "org-owner-001", Date: "2026-05-18", FeedbackCount: 10, RatingSum: 46, AverageRating: 4.6, CommentsCount: 6, Rating4Count: 4, Rating5Count: 6},
		{RestaurantID: "rest-owner-002", OrganizationID: "org-owner-001", Date: "2026-05-18", FeedbackCount: 8, RatingSum: 36, AverageRating: 4.5, CommentsCount: 4, Rating4Count: 4, Rating5Count: 4},
	} {
		if err := writeRepo.UpsertFeedbackDailyRollup(ctx, record); err != nil {
			t.Fatalf("seed feedback rollup %s: %v", record.RestaurantID, err)
		}
	}

	for _, record := range []analytics.RecentActivityRecord{
		{ActivityType: "order_cancelled", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-001", EntityID: "ord-001", Title: "Order #001 cancelled", DetailsJSON: []byte(`{"source":"integration"}`), OccurredAt: now.Add(-12 * time.Minute)},
		{ActivityType: "feedback_submitted", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-002", EntityID: "fb-001", Title: "New 5-star feedback", DetailsJSON: []byte(`{"source":"integration"}`), OccurredAt: now.Add(-5 * time.Minute)},
		{ActivityType: "staff_updated", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-001", EntityID: "staff-001", Title: "North staff updated", DetailsJSON: []byte(`{"source":"integration"}`), OccurredAt: now.Add(-2 * time.Minute)},
		{ActivityType: "restaurant_updated", OrganizationID: "org-owner-001", RestaurantID: "rest-owner-001", EntityID: "rest-001", Title: "Restaurant updated", DetailsJSON: []byte(`{"source":"integration"}`), OccurredAt: now.Add(-90 * time.Second)},
		{ActivityType: "staff_changed", OrganizationID: "org-owner-900", RestaurantID: "rest-owner-900", EntityID: "staff-900", Title: "Other org change", DetailsJSON: []byte(`{"source":"integration"}`), OccurredAt: now.Add(-1 * time.Minute)},
	} {
		if err := writeRepo.AppendRecentActivity(ctx, record); err != nil {
			t.Fatalf("seed recent activity %s: %v", record.EntityID, err)
		}
	}

	if _, err := analyticsdb.SyncAnalyticsReplica(ctx, primaryPool, replicaPool, ""); err != nil {
		t.Fatalf("sync analytics replica: %v", err)
	}

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"owner-token": ownerClaims("org-owner-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     analytics.NewPgxOwnerAggregateRepository(replicaPool),
			ManagerStatsRepo:       analytics.NewPgxManagerStatsRepository(replicaPool),
		},
	)

	overviewResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token")
	if overviewResponse.Code != http.StatusOK {
		t.Fatalf("owner overview status = %d, want %d; body = %s", overviewResponse.Code, http.StatusOK, overviewResponse.Body.String())
	}

	var overview struct {
		TotalRestaurants  int `json:"totalRestaurants"`
		ActiveRestaurants int `json:"activeRestaurants"`
		Aggregated        struct {
			TodayRevenue     float64 `json:"todayRevenue"`
			ActiveStaffCount int64   `json:"activeStaffCount"`
		} `json:"aggregated"`
		ByRestaurant   []map[string]any `json:"byRestaurant"`
		RecentActivity []map[string]any `json:"recentActivity"`
		Freshness      map[string]any    `json:"freshness"`
	}
	if err := json.Unmarshal(overviewResponse.Body.Bytes(), &overview); err != nil {
		t.Fatalf("decode owner overview response: %v; body = %s", err, overviewResponse.Body.String())
	}
	if overview.TotalRestaurants != 2 || overview.ActiveRestaurants != 2 {
		t.Fatalf("overview counts = %#v, want two in-org restaurants", overview)
	}
	if overview.Aggregated.TodayRevenue != 2400.75 {
		t.Fatalf("overview aggregated todayRevenue = %.2f, want %.2f", overview.Aggregated.TodayRevenue, 2400.75)
	}
	if overview.Aggregated.ActiveStaffCount != 3 {
		t.Fatalf("overview activeStaffCount = %d, want %d", overview.Aggregated.ActiveStaffCount, 3)
	}
	if len(overview.ByRestaurant) != 2 || len(overview.RecentActivity) != 3 {
		t.Fatalf("overview lists incorrect: byRestaurant=%d recentActivity=%d", len(overview.ByRestaurant), len(overview.RecentActivity))
	}
	northBranchRow := requireRowByStringField(t, overview.ByRestaurant, "restaurantId", "rest-owner-001")
	if got := requireFloat64Field(t, northBranchRow, "activeStaffCount"); got != 2 {
		t.Fatalf("north branch activeStaffCount = %.0f, want %d", got, 2)
	}
	requireStringField(t, overview.RecentActivity[0], "type", "staff_changed")
	requireStringField(t, overview.RecentActivity[1], "type", "feedback_received")
	requireStringField(t, overview.RecentActivity[2], "type", "order_created")
	for _, row := range overview.RecentActivity {
		if got, ok := row["type"].(string); ok && got == "restaurant_updated" {
			t.Fatalf("owner overview leaked internal recent activity type: %#v", row)
		}
	}
	requireStringField(t, overview.Freshness, "source", "replica")

	aggregateAliasResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/by-restaurant?period=today", "owner-token")
	if aggregateAliasResponse.Code != http.StatusOK {
		t.Fatalf("owner alias status = %d, want %d; body = %s", aggregateAliasResponse.Code, http.StatusOK, aggregateAliasResponse.Body.String())
	}

	var aggregateAlias map[string]any
	if err := json.Unmarshal(aggregateAliasResponse.Body.Bytes(), &aggregateAlias); err != nil {
		t.Fatalf("decode owner aggregate alias response: %v; body = %s", err, aggregateAliasResponse.Body.String())
	}
	if got, ok := aggregateAlias["organizationId"].(string); !ok || got != "org-owner-001" {
		t.Fatalf("aggregate alias organizationId = %#v, want %q", aggregateAlias["organizationId"], "org-owner-001")
	}
	aggregateRows, ok := aggregateAlias["byRestaurant"].([]any)
	if !ok || len(aggregateRows) != 2 {
		t.Fatalf("aggregate alias payload = %#v, want org-owner-001 with two rows", aggregateAlias)
	}
	if _, ok := aggregateAlias["performanceHighlights"].(map[string]any); !ok {
		t.Fatalf("aggregate alias missing performanceHighlights object: %#v", aggregateAlias["performanceHighlights"])
	}
	if revenueTrend, ok := aggregateAlias["revenueTrend"].([]any); !ok || len(revenueTrend) == 0 {
		t.Fatalf("aggregate alias revenueTrend = %#v, want non-empty array", aggregateAlias["revenueTrend"])
	}
	if _, ok := aggregateAlias["trends"].(map[string]any); !ok {
		t.Fatalf("aggregate alias missing trends object: %#v", aggregateAlias["trends"])
	}
	aggregateFreshness, ok := aggregateAlias["freshness"].(map[string]any)
	if !ok {
		t.Fatalf("aggregate alias freshness = %#v, want object", aggregateAlias["freshness"])
	}
	requireStringField(t, aggregateFreshness, "source", "replica")

	liveResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/live", "owner-token")
	if liveResponse.Code != http.StatusNotFound {
		t.Fatalf("owner live route status = %d, want %d; body = %s", liveResponse.Code, http.StatusNotFound, liveResponse.Body.String())
	}

	drilldownResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/restaurants/rest-owner-001/analytics?startDate=2026-05-18&endDate=2026-05-18", "owner-token")
	if drilldownResponse.Code != http.StatusOK {
		t.Fatalf("owner drilldown status = %d, want %d; body = %s", drilldownResponse.Code, http.StatusOK, drilldownResponse.Body.String())
	}

	var drilldown struct {
		RestaurantID      string           `json:"restaurantId"`
		RestaurantName    string           `json:"restaurantName"`
		TopRevenueItems   []map[string]any `json:"topRevenueItems"`
		RevenueByCategory []map[string]any `json:"revenueByCategory"`
		ExtrasRevenue     []map[string]any `json:"extrasRevenue"`
	}
	if err := json.Unmarshal(drilldownResponse.Body.Bytes(), &drilldown); err != nil {
		t.Fatalf("decode owner drilldown response: %v; body = %s", err, drilldownResponse.Body.String())
	}
	if drilldown.RestaurantID != "rest-owner-001" || drilldown.RestaurantName != "North Branch" {
		t.Fatalf("drilldown header = %#v, want scoped restaurant identity", drilldown)
	}
	if len(drilldown.TopRevenueItems) == 0 || len(drilldown.RevenueByCategory) == 0 || len(drilldown.ExtrasRevenue) == 0 {
		t.Fatalf("drilldown charts empty: topRevenueItems=%d revenueByCategory=%d extrasRevenue=%d", len(drilldown.TopRevenueItems), len(drilldown.RevenueByCategory), len(drilldown.ExtrasRevenue))
	}

	crossOrgResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/restaurants/rest-owner-900/analytics?startDate=2026-05-18&endDate=2026-05-18", "owner-token")
	if crossOrgResponse.Code != http.StatusOK {
		t.Fatalf("cross-org owner drilldown status = %d, want %d; body = %s", crossOrgResponse.Code, http.StatusOK, crossOrgResponse.Body.String())
	}

	var crossOrg struct {
		RestaurantID      string           `json:"restaurantId"`
		RestaurantName    string           `json:"restaurantName"`
		TopRevenueItems   []map[string]any `json:"topRevenueItems"`
		RevenueByCategory []map[string]any `json:"revenueByCategory"`
		ExtrasRevenue     []map[string]any `json:"extrasRevenue"`
		Freshness         overviewStatus   `json:"freshness"`
	}
	if err := json.Unmarshal(crossOrgResponse.Body.Bytes(), &crossOrg); err != nil {
		t.Fatalf("decode cross-org owner drilldown response: %v; body = %s", err, crossOrgResponse.Body.String())
	}
	if crossOrg.RestaurantID != "rest-owner-900" || crossOrg.RestaurantName != "" {
		t.Fatalf("cross-org drilldown leaked restaurant identity: %#v", crossOrg)
	}
	if len(crossOrg.TopRevenueItems) != 0 || len(crossOrg.RevenueByCategory) != 0 || len(crossOrg.ExtrasRevenue) != 0 {
		t.Fatalf("cross-org drilldown leaked chart data: %#v", crossOrg)
	}
	if crossOrg.Freshness.Status != "unavailable" {
		t.Fatalf("cross-org freshness.status = %q, want %q", crossOrg.Freshness.Status, "unavailable")
	}
}

func TestSprint32OwnerAnalyticsEndpoints_EmptyStateRemainsUnavailableAndNonLeaky(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t, "up", "-d", "--wait", "--wait-timeout", "60", "postgres", "analytics-service-db-init")

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()
	replicaPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL"])
	defer replicaPool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)
	sprint32TruncateAnalyticsTables(t, ctx, replicaPool)

	if _, err := analyticsdb.SyncAnalyticsReplica(ctx, primaryPool, replicaPool, ""); err != nil {
		t.Fatalf("sync analytics replica: %v", err)
	}

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier: fakeVerifier{tokens: map[string]middleware.AuthClaims{
				"owner-empty-token": ownerClaims("org-owner-empty"),
			}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			OwnerAggregateRepo:     analytics.NewPgxOwnerAggregateRepository(replicaPool),
			ManagerStatsRepo:       analytics.NewPgxManagerStatsRepository(replicaPool),
		},
	)

	overviewResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-empty-token")
	if overviewResponse.Code != http.StatusOK {
		t.Fatalf("empty owner overview status = %d, want %d; body = %s", overviewResponse.Code, http.StatusOK, overviewResponse.Body.String())
	}

	var overview map[string]any
	if err := json.Unmarshal(overviewResponse.Body.Bytes(), &overview); err != nil {
		t.Fatalf("decode empty owner overview response: %v; body = %s", err, overviewResponse.Body.String())
	}
	if got := requireFloat64Field(t, overview, "totalRestaurants"); got != 0 {
		t.Fatalf("empty overview totalRestaurants = %.0f, want 0", got)
	}
	if got := requireFloat64Field(t, overview, "activeRestaurants"); got != 0 {
		t.Fatalf("empty overview activeRestaurants = %.0f, want 0", got)
	}
	aggregatedOverview, ok := overview["aggregated"].(map[string]any)
	if !ok {
		t.Fatalf("empty overview aggregated = %#v, want object", overview["aggregated"])
	}
	if got := requireFloat64Field(t, aggregatedOverview, "todayRevenue"); got != 0 {
		t.Fatalf("empty overview aggregated.todayRevenue = %.2f, want 0", got)
	}
	if rows, ok := overview["byRestaurant"].([]any); !ok || len(rows) != 0 {
		t.Fatalf("empty overview byRestaurant = %#v, want empty array", overview["byRestaurant"])
	}
	if activity, ok := overview["recentActivity"].([]any); !ok || len(activity) != 0 {
		t.Fatalf("empty overview recentActivity = %#v, want empty array", overview["recentActivity"])
	}
	overviewFreshness, ok := overview["freshness"].(map[string]any)
	if !ok {
		t.Fatalf("empty overview freshness = %#v, want object", overview["freshness"])
	}
	if got, ok := overviewFreshness["status"].(string); !ok || got != "unavailable" {
		t.Fatalf("empty overview freshness.status = %#v, want %q", overviewFreshness["status"], "unavailable")
	}

	statsResponse := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/by-restaurant?period=today", "owner-empty-token")
	if statsResponse.Code != http.StatusOK {
		t.Fatalf("empty owner stats status = %d, want %d; body = %s", statsResponse.Code, http.StatusOK, statsResponse.Body.String())
	}

	var stats map[string]any
	if err := json.Unmarshal(statsResponse.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode empty owner stats response: %v; body = %s", err, statsResponse.Body.String())
	}
	aggregatedStats, ok := stats["aggregated"].(map[string]any)
	if !ok {
		t.Fatalf("empty stats aggregated = %#v, want object", stats["aggregated"])
	}
	if got := requireFloat64Field(t, aggregatedStats, "totalRevenue"); got != 0 {
		t.Fatalf("empty stats aggregated.totalRevenue = %.2f, want 0", got)
	}
	if revenueTrend, ok := stats["revenueTrend"].([]any); !ok || len(revenueTrend) != 0 {
		t.Fatalf("empty stats revenueTrend = %#v, want empty array", stats["revenueTrend"])
	}
	if rows, ok := stats["byRestaurant"].([]any); !ok || len(rows) != 0 {
		t.Fatalf("empty stats byRestaurant = %#v, want empty array", stats["byRestaurant"])
	}
	statsFreshness, ok := stats["freshness"].(map[string]any)
	if !ok {
		t.Fatalf("empty stats freshness = %#v, want object", stats["freshness"])
	}
	if got, ok := statsFreshness["status"].(string); !ok || got != "unavailable" {
		t.Fatalf("empty stats freshness.status = %#v, want %q", statsFreshness["status"], "unavailable")
	}
}

func requireRowByStringField(t *testing.T, rows []map[string]any, field string, want string) map[string]any {
	t.Helper()

	for _, row := range rows {
		got, ok := row[field].(string)
		if ok && got == want {
			return row
		}
	}

	t.Fatalf("row with %s=%q not found in %#v", field, want, rows)
	return nil
}

func requireFloat64Field(t *testing.T, payload map[string]any, field string) float64 {
	t.Helper()

	value, ok := payload[field].(float64)
	if !ok {
		t.Fatalf("%s = %#v, want float64", field, payload[field])
	}

	return value
}

func requireStringField(t *testing.T, payload map[string]any, field string, want string) {
	t.Helper()

	value, ok := payload[field].(string)
	if !ok {
		t.Fatalf("%s = %#v, want string", field, payload[field])
	}
	if value != want {
		t.Fatalf("%s = %q, want %q", field, value, want)
	}
}
