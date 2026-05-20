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
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

var _ analytics.ManagerRollupRepository = sprint32ManagerYesterdayRollupRepo{}

func TestSprint32ManagerOverviewEndpoint_ReturnsOperationalDataFromRedisAndAnalyticsStore(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t, "up", "-d", "--wait", "--wait-timeout", "60", "postgres", "redis", "analytics-service-db-init")

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()

	redisClient := sprint32OpenRedisClient(t, values["ANALYTICS_SERVICE_REDIS_URL"])
	defer func() { _ = redisClient.Close() }()

	serviceDate := time.Now().UTC().Format("2006-01-02")
	restaurantID := "rest-sprint32-overview-001"
	organizationID := "org-sprint32-overview-001"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)
	sprint32DeleteRedisPattern(t, redisClient, "analytics:"+restaurantID+":*")

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_restaurants (restaurant_id, organization_id, name, timezone, service_mode, is_active, updated_at)
		VALUES ($1, $2, 'Olive Terrace', 'Africa/Tunis', 'WAITER', TRUE, NOW())
	`, restaurantID, organizationID); err != nil {
		t.Fatalf("insert analytics_restaurants row: %v", err)
	}

	orderOccurredAtA := time.Date(time.Now().UTC().Year(), time.Now().UTC().Month(), time.Now().UTC().Day(), 11, 15, 0, 0, time.UTC)
	orderOccurredAtB := time.Date(time.Now().UTC().Year(), time.Now().UTC().Month(), time.Now().UTC().Day(), 13, 40, 0, 0, time.UTC)

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_recent_orders (
			order_id, organization_id, restaurant_id, table_id, table_number, guest_count, status, total_amount, item_count, created_at, updated_at
		) VALUES
			('ord-overview-001', $1, $2, 'table-7', '7', 3, 'READY', 48.00, 2, $3, NOW()),
			('ord-overview-002', $1, $2, 'table-12', '12', 4, 'PREPARING', 36.25, 1, $4, NOW())
	`, organizationID, restaurantID, orderOccurredAtA, orderOccurredAtB); err != nil {
		t.Fatalf("insert analytics_recent_orders rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_order_facts (
			order_id, organization_id, restaurant_id, service_date, occurred_at, service_mode, table_id, table_number, guest_count, subtotal, discount_amount, total_amount, status, created_at, updated_at
		) VALUES
			('ord-overview-001', $1, $2, $3::date, $4, 'WAITER', 'table-7', '7', 3, 45.00, 0, 48.00, 'SERVED', NOW(), NOW()),
			('ord-overview-002', $1, $2, $3::date, $5, 'SELF_SERVICE', 'table-12', '12', 4, 34.25, 0, 36.25, 'PAID', NOW(), NOW())
	`, organizationID, restaurantID, serviceDate, orderOccurredAtA, orderOccurredAtB); err != nil {
		t.Fatalf("insert analytics_order_facts rows: %v", err)
	}

	if _, err := primaryPool.Exec(ctx, `
		INSERT INTO analytics_order_item_facts (
			order_id, organization_id, restaurant_id, menu_item_id, menu_item_name, category_id, category_name, quantity, unit_price, line_subtotal, line_total, created_at
		) VALUES
			('ord-overview-001', $1, $2, 'item-001', 'Truffle Mushroom Risotto', 'cat-main', 'Main Courses', 2, 24.00, 48.00, 48.00, $3),
			('ord-overview-002', $1, $2, 'item-002', 'Grilled Salmon', 'cat-main', 'Main Courses', 1, 36.25, 36.25, 36.25, $4)
	`, organizationID, restaurantID, orderOccurredAtA, orderOccurredAtB); err != nil {
		t.Fatalf("insert analytics_order_item_facts rows: %v", err)
	}

	liveWriter := analytics.NewRedisManagerLiveCounterWriter(redisClient)
	if err := liveWriter.ApplyOrderCreated(ctx, analytics.LiveCounterOrderCreatedRecord{
		RestaurantID: restaurantID,
		ServiceDate:  serviceDate,
		TotalAmount:  48.00,
	}); err != nil {
		t.Fatalf("seed live order 1: %v", err)
	}
	if err := liveWriter.ApplyOrderCreated(ctx, analytics.LiveCounterOrderCreatedRecord{
		RestaurantID: restaurantID,
		ServiceDate:  serviceDate,
		TotalAmount:  36.25,
	}); err != nil {
		t.Fatalf("seed live order 2: %v", err)
	}
	if err := liveWriter.ApplyOrderStatusChanged(ctx, analytics.LiveCounterOrderStatusChangedRecord{
		RestaurantID:   restaurantID,
		ServiceDate:    serviceDate,
		PreviousStatus: "PENDING",
		NewStatus:      "SERVED",
	}); err != nil {
		t.Fatalf("seed served live status: %v", err)
	}
	if err := liveWriter.ApplyOrderPaid(ctx, analytics.LiveCounterOrderPaidRecord{
		RestaurantID: restaurantID,
		ServiceDate:  serviceDate,
		ServiceMode:  "SELF_SERVICE",
	}); err != nil {
		t.Fatalf("seed paid live status: %v", err)
	}

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims(restaurantID)}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerLiveRepo:        analytics.NewRedisManagerLiveRepositoryWithQueryStore(redisClient, primaryPool),
			ManagerRollupRepo:      sprint32ManagerYesterdayRollupRepo{},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/overview", "manager-token")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		RestaurantName    string           `json:"restaurantName"`
		TodayRevenue      float64          `json:"todayRevenue"`
		TodayOrdersCount  int64            `json:"todayOrdersCount"`
		ActiveOrdersCount int64            `json:"activeOrdersCount"`
		ServedOrdersCount int64            `json:"servedOrdersCount"`
		PaidOrdersCount   int64            `json:"paidOrdersCount"`
		RecentOrders      []map[string]any `json:"recentOrders"`
		PopularItems      []map[string]any `json:"popularItems"`
		RevenueTrend      []map[string]any `json:"revenueTrend"`
		Freshness         overviewStatus   `json:"freshness"`
	}

	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode manager overview response: %v; body = %s", err, response.Body.String())
	}

	if payload.RestaurantName != "Olive Terrace" {
		t.Fatalf("restaurantName = %q, want %q", payload.RestaurantName, "Olive Terrace")
	}
	if payload.TodayRevenue != 84.25 {
		t.Fatalf("todayRevenue = %.2f, want %.2f", payload.TodayRevenue, 84.25)
	}
	if payload.TodayOrdersCount != 2 {
		t.Fatalf("todayOrdersCount = %d, want %d", payload.TodayOrdersCount, 2)
	}
	if payload.ActiveOrdersCount != 0 {
		t.Fatalf("activeOrdersCount = %d, want %d", payload.ActiveOrdersCount, 0)
	}
	if payload.ServedOrdersCount != 1 {
		t.Fatalf("servedOrdersCount = %d, want %d", payload.ServedOrdersCount, 1)
	}
	if payload.PaidOrdersCount != 1 {
		t.Fatalf("paidOrdersCount = %d, want %d", payload.PaidOrdersCount, 1)
	}
	if payload.Freshness.Source != "redis" || payload.Freshness.Status != "fresh" {
		t.Fatalf("freshness = %#v, want fresh redis data", payload.Freshness)
	}
	if len(payload.RecentOrders) != 2 {
		t.Fatalf("recentOrders len = %d, want %d", len(payload.RecentOrders), 2)
	}
	if len(payload.PopularItems) != 2 {
		t.Fatalf("popularItems len = %d, want %d", len(payload.PopularItems), 2)
	}
	if len(payload.RevenueTrend) < 2 {
		t.Fatalf("revenueTrend len = %d, want at least %d", len(payload.RevenueTrend), 2)
	}
}

type sprint32ManagerYesterdayRollupRepo struct{}

func (sprint32ManagerYesterdayRollupRepo) GetDailyRollup(_ context.Context, restaurantID, date string) (analytics.DailyRollup, bool, error) {
	if restaurantID == "" {
		return analytics.DailyRollup{}, false, nil
	}

	return analytics.DailyRollup{
		RestaurantID:      restaurantID,
		Date:              date,
		TotalRevenue:      70.0,
		OrdersCount:       2,
		AverageOrderValue: 35.0,
		UpdatedAt:         time.Now().UTC().Add(-6 * time.Hour),
	}, true, nil
}
