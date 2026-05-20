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
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSprint32ManagerStatsEndpoint_ReturnsChartsFromReplicaShapedData(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t, "up", "-d", "--wait", "--wait-timeout", "60", "postgres", "analytics-service-db-init")

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)

	restaurantID := "rest-sprint32-stats-001"
	organizationID := "org-sprint32-stats-001"

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_daily_rollup (
			id, restaurant_id, organization_id, restaurant_name, timezone, service_mode, date, total_revenue, orders_count, served_count, cancelled_count, average_order_value, peak_hour, created_at, updated_at
		) VALUES
			(gen_random_uuid(), $1, $2, 'Olive Terrace', 'Africa/Tunis', 'WAITER', '2026-05-12', 9200.00, 98, 82, 3, 93.88, 12, NOW(), NOW()),
			(gen_random_uuid(), $1, $2, 'Olive Terrace', 'Africa/Tunis', 'WAITER', '2026-05-13', 10400.00, 110, 91, 4, 94.54, 13, NOW(), NOW()),
			(gen_random_uuid(), $1, $2, 'Olive Terrace', 'Africa/Tunis', 'WAITER', '2026-05-14', 11800.00, 126, 101, 5, 93.65, 14, NOW(), NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_daily_rollup rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_hourly_rollup (
			id, restaurant_id, organization_id, date, hour, revenue, orders_count, active_orders_count, served_orders_count, cancelled_orders_count, created_at
		) VALUES
			(gen_random_uuid(), $1, $2, '2026-05-12', 12, 2565.30, 28, 4, 22, 1, NOW()),
			(gen_random_uuid(), $1, $2, '2026-05-12', 13, 1735.80, 19, 3, 15, 1, NOW()),
			(gen_random_uuid(), $1, $2, '2026-05-13', 19, 1842.10, 22, 5, 18, 0, NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_hourly_rollup rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_item_stats (
			id, restaurant_id, organization_id, menu_item_id, menu_item_name, category_id, category_name, date, ordered_count, revenue, created_at, updated_at
		) VALUES
			(gen_random_uuid(), $1, $2, 'item-001', 'Truffle Mushroom Risotto', 'cat-main', 'Main Courses', '2026-05-12', 28, 840.00, NOW(), NOW()),
			(gen_random_uuid(), $1, $2, 'item-002', 'Grilled Salmon', 'cat-main', 'Main Courses', '2026-05-13', 24, 768.00, NOW(), NOW()),
			(gen_random_uuid(), $1, $2, 'item-003', 'Margherita Pizza', 'cat-main', 'Main Courses', '2026-05-14', 22, 572.00, NOW(), NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_item_stats rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_category_rollup (
			id, organization_id, restaurant_id, category_id, category_name, date, ordered_count, revenue, created_at, updated_at
		) VALUES
			(gen_random_uuid(), $2, $1, 'cat-main', 'Main Courses', '2026-05-12', 40, 6123.00, NOW(), NOW()),
			(gen_random_uuid(), $2, $1, 'cat-drinks', 'Drinks', '2026-05-12', 32, 2714.59, NOW(), NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_category_rollup rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_extra_stats (
			id, organization_id, restaurant_id, extra_id, extra_name, date, ordered_count, revenue, created_at, updated_at
		) VALUES
			(gen_random_uuid(), $2, $1, 'extra-001', 'Extra Cheese', '2026-05-12', 41, 612.30, NOW(), NOW()),
			(gen_random_uuid(), $2, $1, 'extra-002', 'Avocado', '2026-05-13', 33, 487.90, NOW(), NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_extra_stats rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_status_rollup (
			id, organization_id, restaurant_id, date, status, orders_count, revenue, created_at, updated_at
		) VALUES
			(gen_random_uuid(), $2, $1, '2026-05-12', 'SERVED', 82, 9200.00, NOW(), NOW()),
			(gen_random_uuid(), $2, $1, '2026-05-12', 'PAID', 61, 7100.00, NOW(), NOW()),
			(gen_random_uuid(), $2, $1, '2026-05-12', 'CANCELLED', 3, 0, NOW(), NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_status_rollup rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_replica_sync_state (sync_name, primary_high_watermark, replica_high_watermark, last_synced_at, status, details)
		VALUES ('analytics-read-replica', NOW(), NOW(), NOW(), 'ok', '{}'::jsonb)
		ON CONFLICT (sync_name) DO UPDATE
		SET primary_high_watermark = EXCLUDED.primary_high_watermark,
		    replica_high_watermark = EXCLUDED.replica_high_watermark,
		    last_synced_at = EXCLUDED.last_synced_at,
		    status = EXCLUDED.status,
		    details = EXCLUDED.details
	`); err != nil {
		t.Fatalf("upsert analytics_replica_sync_state: %v", err)
	}

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims(restaurantID)}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo:       analytics.NewPgxManagerStatsRepository(primaryPool),
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?startDate=2026-05-12&endDate=2026-05-14", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Summary struct {
			PeakDay  string `json:"peakDay"`
			PeakHour string `json:"peakHour"`
		} `json:"summary"`
		RevenueByDay      []map[string]any `json:"revenueByDay"`
		OrdersByStatus    map[string]int64 `json:"ordersByStatus"`
		TopItems          []map[string]any `json:"topItems"`
		TopRevenueItems   []map[string]any `json:"topRevenueItems"`
		RevenueByCategory []map[string]any `json:"revenueByCategory"`
		OrdersByHour      []map[string]any `json:"ordersByHour"`
		PeakHours         []map[string]any `json:"peakHours"`
		PeakDays          []map[string]any `json:"peakDays"`
		ExtrasRevenue     []map[string]any `json:"extrasRevenue"`
		Freshness         overviewStatus   `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Summary.PeakDay == "" || payload.Summary.PeakHour == "" {
		t.Fatalf("summary = %#v, want non-empty peak labels", payload.Summary)
	}
	if len(payload.RevenueByDay) != 3 {
		t.Fatalf("revenueByDay len = %d, want %d", len(payload.RevenueByDay), 3)
	}
	if payload.OrdersByStatus["SERVED"] == 0 {
		t.Fatalf("ordersByStatus = %#v, want served counts", payload.OrdersByStatus)
	}
	if len(payload.TopItems) == 0 || len(payload.TopRevenueItems) == 0 {
		t.Fatalf("top item charts were empty: topItems=%d topRevenueItems=%d", len(payload.TopItems), len(payload.TopRevenueItems))
	}
	if len(payload.RevenueByCategory) == 0 {
		t.Fatal("revenueByCategory was empty")
	}
	if len(payload.OrdersByHour) == 0 || len(payload.PeakHours) == 0 || len(payload.PeakDays) == 0 {
		t.Fatalf("hour/day charts empty: ordersByHour=%d peakHours=%d peakDays=%d", len(payload.OrdersByHour), len(payload.PeakHours), len(payload.PeakDays))
	}
	if len(payload.ExtrasRevenue) == 0 {
		t.Fatal("extrasRevenue was empty")
	}
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestSprint32ManagerStatsEndpoint_EmptyDatasetReturnsOnlyEmptyCharts(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t, "up", "-d", "--wait", "--wait-timeout", "60", "postgres", "analytics-service-db-init")

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)
	sprint32UpsertReplicaSyncState(t, ctx, primaryPool)

	restaurantID := "rest-sprint32-empty-001"
	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims(restaurantID)}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo:       analytics.NewPgxManagerStatsRepository(primaryPool),
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?period=week", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Summary struct {
			TotalRevenue      float64 `json:"totalRevenue"`
			TotalOrders       int64   `json:"totalOrders"`
			AverageOrderValue float64 `json:"averageOrderValue"`
		} `json:"summary"`
		RevenueByDay      []map[string]any `json:"revenueByDay"`
		OrdersByStatus    map[string]int64 `json:"ordersByStatus"`
		TopItems          []map[string]any `json:"topItems"`
		TopRevenueItems   []map[string]any `json:"topRevenueItems"`
		RevenueByCategory []map[string]any `json:"revenueByCategory"`
		OrdersByHour      []map[string]any `json:"ordersByHour"`
		PeakHours         []map[string]any `json:"peakHours"`
		PeakDays          []map[string]any `json:"peakDays"`
		ExtrasRevenue     []map[string]any `json:"extrasRevenue"`
		Freshness         overviewStatus   `json:"freshness"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode empty manager stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Summary.TotalRevenue != 0 || payload.Summary.TotalOrders != 0 || payload.Summary.AverageOrderValue != 0 {
		t.Fatalf("summary = %#v, want zero summary for empty dataset", payload.Summary)
	}
	if len(payload.RevenueByDay) != 0 || len(payload.TopItems) != 0 || len(payload.TopRevenueItems) != 0 ||
		len(payload.RevenueByCategory) != 0 || len(payload.OrdersByHour) != 0 || len(payload.PeakHours) != 0 ||
		len(payload.PeakDays) != 0 || len(payload.ExtrasRevenue) != 0 {
		t.Fatalf("expected all chart arrays empty, got revenueByDay=%d topItems=%d topRevenueItems=%d revenueByCategory=%d ordersByHour=%d peakHours=%d peakDays=%d extrasRevenue=%d",
			len(payload.RevenueByDay), len(payload.TopItems), len(payload.TopRevenueItems), len(payload.RevenueByCategory), len(payload.OrdersByHour), len(payload.PeakHours), len(payload.PeakDays), len(payload.ExtrasRevenue))
	}
	if len(payload.OrdersByStatus) != 0 {
		t.Fatalf("ordersByStatus = %#v, want empty status map for empty dataset", payload.OrdersByStatus)
	}
	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}
}

func TestSprint32ManagerStatsEndpoint_DerivesCategoryItemAndExtraChartsFromImmutableFacts(t *testing.T) {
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
	reader := analytics.NewPgxRollupFactReader(primaryPool)
	worker := analytics.NewRollupFlushWorker(reader, writeRepo)
	finalizer := analytics.NewDailyRollupFinalizer(reader, writeRepo)

	restaurantID := "rest-sprint32-lineage-001"
	organizationID := "org-sprint32-lineage-001"
	serviceDate := "2026-05-18"

	orderOneAt := time.Date(2026, time.May, 18, 12, 15, 0, 0, time.UTC)
	orderTwoAt := time.Date(2026, time.May, 18, 13, 45, 0, 0, time.UTC)

	for _, record := range []analytics.OrderFactRecord{
		{
			OrderID:        "ord-lineage-001",
			OrganizationID: organizationID,
			RestaurantID:   restaurantID,
			ServiceDate:    serviceDate,
			OccurredAt:     orderOneAt,
			ServiceMode:    "WAITER",
			TableID:        "table-7",
			TableNumber:    "7",
			GuestCount:     3,
			Subtotal:       48,
			DiscountAmount: 0,
			TotalAmount:    48,
			Status:         "SERVED",
			PaymentStatus:  "PAID",
			SourceEventID:  "evt-lineage-001",
		},
		{
			OrderID:        "ord-lineage-002",
			OrganizationID: organizationID,
			RestaurantID:   restaurantID,
			ServiceDate:    serviceDate,
			OccurredAt:     orderTwoAt,
			ServiceMode:    "SELF_SERVICE",
			TableID:        "table-12",
			TableNumber:    "12",
			GuestCount:     2,
			Subtotal:       41.25,
			DiscountAmount: 0,
			TotalAmount:    41.25,
			Status:         "PAID",
			PaymentStatus:  "PAID",
			SourceEventID:  "evt-lineage-002",
		},
	} {
		if err := writeRepo.UpsertOrderFact(ctx, record); err != nil {
			t.Fatalf("seed order fact %s: %v", record.OrderID, err)
		}
	}

	for _, record := range []analytics.OrderItemFactRecord{
		{
			OrderID:        "ord-lineage-001",
			OrganizationID: organizationID,
			RestaurantID:   restaurantID,
			MenuItemID:     "item-001",
			MenuItemName:   "Truffle Mushroom Risotto",
			CategoryID:     "cat-main",
			CategoryName:   "Main Courses",
			Quantity:       2,
			UnitPrice:      24,
			LineSubtotal:   48,
			LineTotal:      48,
		},
		{
			OrderID:        "ord-lineage-002",
			OrganizationID: organizationID,
			RestaurantID:   restaurantID,
			MenuItemID:     "item-002",
			MenuItemName:   "Grilled Salmon",
			CategoryID:     "cat-main",
			CategoryName:   "Main Courses",
			Quantity:       1,
			UnitPrice:      41.25,
			LineSubtotal:   41.25,
			LineTotal:      41.25,
		},
	} {
		if err := writeRepo.InsertOrderItemFact(ctx, record); err != nil {
			t.Fatalf("seed order item fact %s/%s: %v", record.OrderID, record.MenuItemID, err)
		}
	}

	for _, record := range []analytics.OrderExtraFactRecord{
		{
			OrderID:        "ord-lineage-001",
			OrganizationID: organizationID,
			RestaurantID:   restaurantID,
			MenuItemID:     "item-001",
			ExtraID:        "extra-001",
			ExtraName:      "Extra Cheese",
			Quantity:       2,
			UnitPrice:      3.5,
			TotalPrice:     7,
		},
		{
			OrderID:        "ord-lineage-002",
			OrganizationID: organizationID,
			RestaurantID:   restaurantID,
			MenuItemID:     "item-002",
			ExtraID:        "extra-002",
			ExtraName:      "Avocado",
			Quantity:       1,
			UnitPrice:      4.25,
			TotalPrice:     4.25,
		},
	} {
		if err := writeRepo.InsertOrderExtraFact(ctx, record); err != nil {
			t.Fatalf("seed order extra fact %s/%s: %v", record.OrderID, record.ExtraID, err)
		}
	}

	if err := worker.FlushServiceDate(ctx, restaurantID, serviceDate); err != nil {
		t.Fatalf("flush rollups from immutable facts: %v", err)
	}
	if err := finalizer.FinalizeServiceDate(ctx, analytics.DailyFinalizerRestaurant{
		RestaurantID:   restaurantID,
		OrganizationID: organizationID,
		RestaurantName: "Olive Terrace",
		Timezone:       "UTC",
		ServiceMode:    "WAITER",
	}, serviceDate); err != nil {
		t.Fatalf("finalize daily rollup from immutable facts: %v", err)
	}

	if _, err := analyticsdb.SyncAnalyticsReplica(ctx, primaryPool, replicaPool, ""); err != nil {
		t.Fatalf("sync analytics replica: %v", err)
	}

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims(restaurantID)}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo:       analytics.NewPgxManagerStatsRepository(replicaPool),
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?startDate=2026-05-18&endDate=2026-05-18", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		TopItems []struct {
			MenuItemID string  `json:"menuItemId"`
			Name       string  `json:"name"`
			Revenue    float64 `json:"revenue"`
		} `json:"topItems"`
		TopRevenueItems []struct {
			MenuItemID string  `json:"menuItemId"`
			Name       string  `json:"name"`
			Revenue    float64 `json:"revenue"`
		} `json:"topRevenueItems"`
		RevenueByCategory []struct {
			CategoryID string  `json:"categoryId"`
			Name       string  `json:"name"`
			Revenue    float64 `json:"revenue"`
		} `json:"revenueByCategory"`
		ExtrasRevenue []struct {
			ExtraID  string  `json:"extraId"`
			Name     string  `json:"name"`
			Revenue  float64 `json:"revenue"`
			Quantity int64   `json:"quantity"`
		} `json:"extrasRevenue"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode lineage manager stats response: %v; body = %s", err, response.Body.String())
	}

	if len(payload.TopItems) == 0 || payload.TopItems[0].MenuItemID != "item-001" || payload.TopItems[0].Revenue != 48 {
		t.Fatalf("topItems = %#v, want immutable-fact derived risotto lead", payload.TopItems)
	}
	if len(payload.TopRevenueItems) == 0 || payload.TopRevenueItems[0].MenuItemID != "item-001" {
		t.Fatalf("topRevenueItems = %#v, want immutable-fact derived revenue ranking", payload.TopRevenueItems)
	}
	if len(payload.RevenueByCategory) != 1 || payload.RevenueByCategory[0].CategoryID != "cat-main" || payload.RevenueByCategory[0].Revenue != 89.25 {
		t.Fatalf("revenueByCategory = %#v, want immutable-fact derived category total", payload.RevenueByCategory)
	}
	if len(payload.ExtrasRevenue) != 2 || payload.ExtrasRevenue[0].ExtraID != "extra-001" || payload.ExtrasRevenue[0].Revenue != 7 {
		t.Fatalf("extrasRevenue = %#v, want immutable-fact derived extra ranking", payload.ExtrasRevenue)
	}
}

func sprint32UpsertReplicaSyncState(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	_, err := pool.Exec(ctx, `
		INSERT INTO analytics_replica_sync_state (sync_name, primary_high_watermark, replica_high_watermark, last_synced_at, status, details)
		VALUES ('analytics-read-replica', NOW(), NOW(), NOW(), 'healthy', '{}'::jsonb)
		ON CONFLICT (sync_name) DO UPDATE
		SET primary_high_watermark = EXCLUDED.primary_high_watermark,
		    replica_high_watermark = EXCLUDED.replica_high_watermark,
		    last_synced_at = EXCLUDED.last_synced_at,
		    status = EXCLUDED.status,
		    details = EXCLUDED.details
	`)
	if err != nil {
		t.Fatalf("upsert analytics_replica_sync_state: %v", err)
	}
}
