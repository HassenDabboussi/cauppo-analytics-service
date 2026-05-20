//go:build compose
// +build compose

package integration_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	analyticsdb "github.com/cauppo/analytics-service/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

var sprint32ReplicaSyncTables = []string{
	"analytics_events_processed",
	"analytics_restaurants",
	"analytics_menu_items",
	"analytics_extras",
	"analytics_staff_members",
	"analytics_recent_orders",
	"analytics_recent_activity",
	"analytics_order_facts",
	"analytics_order_item_facts",
	"analytics_order_extra_facts",
	"analytics_daily_rollup",
	"analytics_hourly_rollup",
	"analytics_item_stats",
	"analytics_category_rollup",
	"analytics_extra_stats",
	"analytics_status_rollup",
	"analytics_feedback_daily_rollup",
	"analytics_replica_sync_state",
}

func TestSprint32ReplicaSyncMakesReplicaReadsMeaningful(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t,
		"up",
		"-d",
		"--wait",
		"--wait-timeout",
		"60",
		"postgres",
		"analytics-service-db-init",
	)

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()
	replicaPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL"])
	defer replicaPool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)
	sprint32TruncateAnalyticsTables(t, ctx, replicaPool)

	writeRepo := analytics.NewPgxProjectionWriteRepository(primaryPool)
	now := time.Date(2026, time.May, 17, 16, 45, 0, 0, time.UTC)

	seedRestaurant := func(record analytics.RestaurantProjectionRecord) {
		t.Helper()
		if err := writeRepo.UpsertRestaurantProjection(ctx, record); err != nil {
			t.Fatalf("seed restaurant %s: %v", record.RestaurantID, err)
		}
	}
	seedRestaurant(analytics.RestaurantProjectionRecord{
		RestaurantID:   "rest-001",
		OrganizationID: "org-001",
		Name:           "North Branch",
		Timezone:       "Africa/Tunis",
		ServiceMode:    "dine_in",
		IsActive:       true,
		LastEventID:    "evt-rest-001",
	})
	seedRestaurant(analytics.RestaurantProjectionRecord{
		RestaurantID:   "rest-002",
		OrganizationID: "org-001",
		Name:           "South Branch",
		Timezone:       "Africa/Tunis",
		ServiceMode:    "delivery",
		IsActive:       true,
		LastEventID:    "evt-rest-002",
	})
	seedRestaurant(analytics.RestaurantProjectionRecord{
		RestaurantID:   "rest-900",
		OrganizationID: "org-900",
		Name:           "Other Org",
		Timezone:       "Africa/Tunis",
		ServiceMode:    "dine_in",
		IsActive:       true,
		LastEventID:    "evt-rest-900",
	})

	for _, record := range []analytics.StaffProjectionRecord{
		{
			StaffAssignmentID: "staff-001",
			OrganizationID:    "org-001",
			RestaurantID:      "rest-001",
			UserID:            "user-001",
			FullName:          "North Lead",
			Role:              "manager",
			EmploymentStatus:  "active",
			IsActive:          true,
		},
		{
			StaffAssignmentID: "staff-002",
			OrganizationID:    "org-001",
			RestaurantID:      "rest-001",
			UserID:            "user-002",
			FullName:          "North Server",
			Role:              "staff",
			EmploymentStatus:  "active",
			IsActive:          true,
		},
		{
			StaffAssignmentID: "staff-003",
			OrganizationID:    "org-001",
			RestaurantID:      "rest-002",
			UserID:            "user-003",
			FullName:          "South Chef",
			Role:              "staff",
			EmploymentStatus:  "active",
			IsActive:          true,
		},
		{
			StaffAssignmentID: "staff-900",
			OrganizationID:    "org-900",
			RestaurantID:      "rest-900",
			UserID:            "user-900",
			FullName:          "Other Org Staff",
			Role:              "manager",
			EmploymentStatus:  "active",
			IsActive:          true,
		},
	} {
		if err := writeRepo.UpsertStaffProjection(ctx, record); err != nil {
			t.Fatalf("seed staff %s: %v", record.StaffAssignmentID, err)
		}
	}

	for _, record := range []analytics.DailyRollupWriteRecord{
		{
			RestaurantID:      "rest-001",
			OrganizationID:    "org-001",
			Date:              "2026-05-17",
			RestaurantName:    "North Branch",
			Timezone:          "Africa/Tunis",
			ServiceMode:       "dine_in",
			TotalRevenue:      1200.50,
			OrdersCount:       15,
			ServedCount:       12,
			CancelledCount:    1,
			AverageOrderValue: 80.03,
		},
		{
			RestaurantID:      "rest-002",
			OrganizationID:    "org-001",
			Date:              "2026-05-17",
			RestaurantName:    "South Branch",
			Timezone:          "Africa/Tunis",
			ServiceMode:       "delivery",
			TotalRevenue:      800.25,
			OrdersCount:       10,
			ServedCount:       8,
			CancelledCount:    1,
			AverageOrderValue: 80.03,
		},
		{
			RestaurantID:      "rest-900",
			OrganizationID:    "org-900",
			Date:              "2026-05-17",
			RestaurantName:    "Other Org",
			Timezone:          "Africa/Tunis",
			ServiceMode:       "dine_in",
			TotalRevenue:      999.99,
			OrdersCount:       9,
			ServedCount:       9,
			CancelledCount:    0,
			AverageOrderValue: 111.11,
		},
	} {
		if err := writeRepo.UpsertDailyRollup(ctx, record); err != nil {
			t.Fatalf("seed daily rollup %s: %v", record.RestaurantID, err)
		}
	}

	for _, record := range []analytics.HourlyRollupWriteRecord{
		{
			RestaurantID:         "rest-001",
			OrganizationID:       "org-001",
			Date:                 "2026-05-17",
			Hour:                 15,
			Revenue:              430.00,
			OrdersCount:          5,
			ActiveOrdersCount:    2,
			ServedOrdersCount:    4,
			CancelledOrdersCount: 0,
		},
		{
			RestaurantID:         "rest-001",
			OrganizationID:       "org-001",
			Date:                 "2026-05-17",
			Hour:                 16,
			Revenue:              770.50,
			OrdersCount:          10,
			ActiveOrdersCount:    3,
			ServedOrdersCount:    8,
			CancelledOrdersCount: 1,
		},
		{
			RestaurantID:         "rest-002",
			OrganizationID:       "org-001",
			Date:                 "2026-05-17",
			Hour:                 16,
			Revenue:              800.25,
			OrdersCount:          10,
			ActiveOrdersCount:    4,
			ServedOrdersCount:    8,
			CancelledOrdersCount: 1,
		},
	} {
		if err := writeRepo.UpsertHourlyRollup(ctx, record); err != nil {
			t.Fatalf("seed hourly rollup %s@%d: %v", record.RestaurantID, record.Hour, err)
		}
	}

	for _, record := range []analytics.FeedbackDailyRollupWriteRecord{
		{
			RestaurantID:   "rest-001",
			OrganizationID: "org-001",
			Date:           "2026-05-17",
			FeedbackCount:  10,
			RatingSum:      46,
			AverageRating:  4.6,
			CommentsCount:  5,
			Rating4Count:   4,
			Rating5Count:   6,
		},
		{
			RestaurantID:   "rest-002",
			OrganizationID: "org-001",
			Date:           "2026-05-17",
			FeedbackCount:  8,
			RatingSum:      36,
			AverageRating:  4.5,
			CommentsCount:  4,
			Rating4Count:   4,
			Rating5Count:   4,
		},
	} {
		if err := writeRepo.UpsertFeedbackDailyRollup(ctx, record); err != nil {
			t.Fatalf("seed feedback rollup %s: %v", record.RestaurantID, err)
		}
	}

	for _, record := range []analytics.RecentActivityRecord{
		{
			ActivityType:   "order_paid",
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
			EntityID:       "order-001",
			Title:          "Order #001 paid",
			DetailsJSON:    []byte(`{"source":"integration"}`),
			OccurredAt:     now.Add(-10 * time.Minute),
		},
		{
			ActivityType:   "feedback_received",
			OrganizationID: "org-001",
			RestaurantID:   "rest-002",
			EntityID:       "feedback-001",
			Title:          "New 5-star feedback",
			DetailsJSON:    []byte(`{"source":"integration"}`),
			OccurredAt:     now.Add(-5 * time.Minute),
		},
		{
			ActivityType:   "staff_changed",
			OrganizationID: "org-900",
			RestaurantID:   "rest-900",
			EntityID:       "staff-900",
			Title:          "Other org change",
			DetailsJSON:    []byte(`{"source":"integration"}`),
			OccurredAt:     now.Add(-1 * time.Minute),
		},
	} {
		if err := writeRepo.AppendRecentActivity(ctx, record); err != nil {
			t.Fatalf("seed recent activity %s: %v", record.EntityID, err)
		}
	}

	syncResult, err := analyticsdb.SyncAnalyticsReplica(ctx, primaryPool, replicaPool, "")
	if err != nil {
		t.Fatalf("sync analytics replica: %v", err)
	}
	if syncResult.TableRowCounts["analytics_daily_rollup"] != 3 {
		t.Fatalf("daily rollup sync count = %d, want %d", syncResult.TableRowCounts["analytics_daily_rollup"], 3)
	}
	if syncResult.TableRowCounts["analytics_recent_activity"] != 3 {
		t.Fatalf("recent activity sync count = %d, want %d", syncResult.TableRowCounts["analytics_recent_activity"], 3)
	}

	managerRepo := analytics.NewPgxManagerStatsRepository(replicaPool)
	stats, replicaAsOf, err := managerRepo.GetStats(ctx, "rest-001", "today", "2026-05-17", "2026-05-17")
	if err != nil {
		t.Fatalf("read manager stats from replica: %v", err)
	}
	if stats.TotalRevenue != 1200.50 {
		t.Fatalf("manager total revenue = %.2f, want %.2f", stats.TotalRevenue, 1200.50)
	}
	if stats.OrdersCount != 15 {
		t.Fatalf("manager orders count = %d, want %d", stats.OrdersCount, 15)
	}
	if stats.PeakHour != "4 PM - 5 PM" {
		t.Fatalf("manager peak hour = %q, want %q from hourly rollup aggregation", stats.PeakHour, "4 PM - 5 PM")
	}
	if replicaAsOf.IsZero() {
		t.Fatal("manager replicaAsOf was zero; freshness must come from replica sync state")
	}
	if replicaAsOf.Before(syncResult.LastSyncedAt.Add(-5*time.Second)) || replicaAsOf.After(syncResult.LastSyncedAt.Add(5*time.Second)) {
		t.Fatalf("manager replicaAsOf = %s, want approximately %s", replicaAsOf.Format(time.RFC3339), syncResult.LastSyncedAt.Format(time.RFC3339))
	}

	ownerRepo := analytics.NewPgxOwnerAggregateRepository(replicaPool)
	overview, ok, err := ownerRepo.GetOrgOverview(ctx, "org-001", "2026-05-17")
	if err != nil {
		t.Fatalf("read owner overview from replica: %v", err)
	}
	if !ok {
		t.Fatal("owner overview reported no data after replica sync")
	}
	if overview.TotalRestaurants != 2 {
		t.Fatalf("owner totalRestaurants = %d, want %d", overview.TotalRestaurants, 2)
	}
	if overview.ActiveRestaurants != 2 {
		t.Fatalf("owner activeRestaurants = %d, want %d", overview.ActiveRestaurants, 2)
	}
	if overview.Aggregated.TodayRevenue != 2000.75 {
		t.Fatalf("owner aggregated todayRevenue = %.2f, want %.2f", overview.Aggregated.TodayRevenue, 2000.75)
	}
	if overview.Aggregated.TodayOrdersCount != 25 {
		t.Fatalf("owner aggregated todayOrdersCount = %d, want %d", overview.Aggregated.TodayOrdersCount, 25)
	}
	if overview.Aggregated.ActiveOrdersCount != 7 {
		t.Fatalf("owner aggregated activeOrdersCount = %d, want %d", overview.Aggregated.ActiveOrdersCount, 7)
	}
	if overview.Aggregated.ActiveStaffCount != 3 {
		t.Fatalf("owner aggregated activeStaffCount = %d, want %d", overview.Aggregated.ActiveStaffCount, 3)
	}
	if overview.Aggregated.TotalStaff != 3 {
		t.Fatalf("owner aggregated totalStaff = %d, want %d", overview.Aggregated.TotalStaff, 3)
	}
	if overview.Aggregated.AverageRating != 4.55 {
		t.Fatalf("owner aggregated averageRating = %.2f, want %.2f", overview.Aggregated.AverageRating, 4.55)
	}
	if len(overview.ByRestaurant) != 2 {
		t.Fatalf("owner byRestaurant len = %d, want %d", len(overview.ByRestaurant), 2)
	}
	if overview.ByRestaurant[0].RestaurantID != "rest-001" {
		t.Fatalf("top restaurant = %q, want %q", overview.ByRestaurant[0].RestaurantID, "rest-001")
	}
	if overview.ByRestaurant[0].ActiveStaffCount != 2 {
		t.Fatalf("top restaurant activeStaffCount = %d, want %d", overview.ByRestaurant[0].ActiveStaffCount, 2)
	}
	if len(overview.RecentActivity) != 2 {
		t.Fatalf("owner recentActivity len = %d, want %d", len(overview.RecentActivity), 2)
	}
	if overview.RecentActivity[0].RestaurantID == "rest-900" {
		t.Fatalf("owner recentActivity leaked another organization: %#v", overview.RecentActivity[0])
	}
	if overview.CapturedAt.IsZero() {
		t.Fatal("owner overview capturedAt was zero; freshness must come from replica sync state")
	}
	if overview.CapturedAt.Before(syncResult.LastSyncedAt.Add(-5*time.Second)) || overview.CapturedAt.After(syncResult.LastSyncedAt.Add(5*time.Second)) {
		t.Fatalf("owner capturedAt = %s, want approximately %s", overview.CapturedAt.Format(time.RFC3339), syncResult.LastSyncedAt.Format(time.RFC3339))
	}
}

func sprint32ReadEnvValues(t *testing.T, envFile string) map[string]string {
	t.Helper()

	content, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env file %s: %v", envFile, err)
	}

	return composeBootstrapParseEnvText(string(content))
}

func sprint32OpenPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()

	if strings.TrimSpace(dsn) == "" {
		t.Fatal("dsn is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	normalizedDSN, err := sprint32NormalizeHostRunDSN(dsn)
	if err != nil {
		t.Fatalf("normalize host-run dsn: %v", err)
	}

	pool, err := pgxpool.New(ctx, normalizedDSN)
	if err != nil {
		t.Fatalf("open pgx pool: %v", err)
	}

	return pool
}

func sprint32NormalizeHostRunDSN(dsn string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}

	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" || host == "postgres" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "5432"
	}
	parsed.Host = host + ":" + port

	query := parsed.Query()
	query.Set("sslmode", "disable")
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

func sprint32TruncateAnalyticsTables(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(ctx, "TRUNCATE "+strings.Join(sprint32ReplicaSyncTables, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate analytics tables: %v", err)
	}
}
