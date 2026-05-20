package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// RedisManagerLiveRepository reads live counter data from Redis.
type RedisManagerLiveRepository struct {
	client *redis.Client
	pool   *pgxpool.Pool
}

func NewRedisManagerLiveRepository(client *redis.Client) *RedisManagerLiveRepository {
	return &RedisManagerLiveRepository{client: client}
}

func NewRedisManagerLiveRepositoryWithQueryStore(client *redis.Client, pool *pgxpool.Pool) *RedisManagerLiveRepository {
	return &RedisManagerLiveRepository{client: client, pool: pool}
}

func (r *RedisManagerLiveRepository) GetTodayOverview(ctx context.Context, restaurantID, date string) (LiveOverview, bool, error) {
	if r == nil || r.client == nil {
		return LiveOverview{}, false, nil
	}

	prefix := "analytics:" + restaurantID + ":" + date

	pipe := r.client.Pipeline()
	revenueCmd := pipe.Get(ctx, prefix+":revenue")
	ordersCmd := pipe.Get(ctx, prefix+":orders")
	servedCmd := pipe.Get(ctx, prefix+":served")
	cancelledCmd := pipe.Get(ctx, prefix+":cancelled")
	paidCmd := pipe.Get(ctx, prefix+":paid")
	activeCmd := pipe.Get(ctx, prefix+":active")

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return LiveOverview{}, false, err
	}

	revenueStr, err := revenueCmd.Result()
	if errors.Is(err, redis.Nil) {
		return LiveOverview{}, false, nil
	}
	if err != nil {
		return LiveOverview{}, false, err
	}

	var revenue float64
	if err := json.Unmarshal([]byte(revenueStr), &revenue); err != nil {
		return LiveOverview{}, false, err
	}

	parseCounter := func(cmd *redis.StringCmd) (int64, error) {
		value, err := cmd.Result()
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}

		var parsed int64
		if err := json.Unmarshal([]byte(value), &parsed); err != nil {
			return 0, err
		}

		return parsed, nil
	}

	ordersCount, err := parseCounter(ordersCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	servedCount, err := parseCounter(servedCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	if _, err := parseCounter(cancelledCmd); err != nil {
		return LiveOverview{}, false, err
	}

	cancelledCount, err := parseCounter(cancelledCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	paidCount, err := parseCounter(paidCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	activeCount, err := parseCounter(activeCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	overview := LiveOverview{
		RestaurantID:      restaurantID,
		Date:              date,
		TodayRevenue:      revenue,
		TodayOrdersCount:  ordersCount,
		ServedOrdersCount: servedCount,
		PaidOrdersCount:   paidCount,
		CancelledCount:    cancelledCount,
		ActiveOrdersCount: activeCount,
		CapturedAt:        time.Now().UTC(),
	}

	if overview.TodayOrdersCount > 0 {
		overview.TodayAverageOrder = revenue / float64(overview.TodayOrdersCount)
	}

	if err := r.enrichOverviewFromAnalyticsStore(ctx, &overview); err != nil {
		return LiveOverview{}, false, err
	}

	return overview, true, nil
}

func (r *RedisManagerLiveRepository) enrichOverviewFromAnalyticsStore(ctx context.Context, overview *LiveOverview) error {
	if r == nil || r.pool == nil || overview == nil {
		return nil
	}

	const restaurantQ = `
		SELECT name
		FROM analytics_restaurants
		WHERE restaurant_id = $1
		LIMIT 1`

	_ = r.pool.QueryRow(ctx, restaurantQ, overview.RestaurantID).Scan(&overview.RestaurantName)

	const recentOrdersQ = `
		SELECT order_id, table_number, total_amount, status, item_count, guest_count, created_at
		FROM analytics_recent_orders
		WHERE restaurant_id = $1
		ORDER BY created_at DESC, updated_at DESC
		LIMIT 8`

	recentOrderRows, err := r.pool.Query(ctx, recentOrdersQ, overview.RestaurantID)
	if err != nil {
		return err
	}
	defer recentOrderRows.Close()

	overview.RecentOrders = make([]LiveRecentOrder, 0, 8)
	for recentOrderRows.Next() {
		var (
			order     LiveRecentOrder
			createdAt time.Time
		)

		if err := recentOrderRows.Scan(
			&order.ID,
			&order.TableNumber,
			&order.TotalPrice,
			&order.Status,
			&order.ItemCount,
			&order.GuestCount,
			&createdAt,
		); err != nil {
			return err
		}

		order.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		overview.RecentOrders = append(overview.RecentOrders, order)
	}
	if err := recentOrderRows.Err(); err != nil {
		return err
	}

	const popularItemsQ = `
		SELECT menu_item_id, menu_item_name, COALESCE(SUM(quantity), 0)::bigint, COALESCE(SUM(line_total), 0)
		FROM analytics_order_item_facts
		WHERE restaurant_id = $1
		  AND order_id IN (
		  	SELECT order_id
		  	FROM analytics_order_facts
		  	WHERE restaurant_id = $1
		  	  AND service_date = $2
		  )
		GROUP BY menu_item_id, menu_item_name
		ORDER BY COALESCE(SUM(quantity), 0) DESC, COALESCE(SUM(line_total), 0) DESC, menu_item_name ASC
		LIMIT 8`

	popularItemRows, err := r.pool.Query(ctx, popularItemsQ, overview.RestaurantID, overview.Date)
	if err != nil {
		return err
	}
	defer popularItemRows.Close()

	overview.PopularItems = make([]LivePopularItem, 0, 8)
	for popularItemRows.Next() {
		var item LivePopularItem
		if err := popularItemRows.Scan(&item.MenuItemID, &item.Name, &item.OrderedCount, &item.Revenue); err != nil {
			return err
		}
		overview.PopularItems = append(overview.PopularItems, item)
	}
	if err := popularItemRows.Err(); err != nil {
		return err
	}

	const revenueTrendQ = `
		SELECT
			EXTRACT(HOUR FROM of.occurred_at AT TIME ZONE COALESCE(NULLIF(rs.timezone, ''), 'UTC'))::int AS bucket_hour,
			COALESCE(SUM(total_amount), 0),
			COUNT(*)::bigint
		FROM analytics_order_facts of
		JOIN analytics_restaurants rs
		  ON rs.restaurant_id = of.restaurant_id
		WHERE of.restaurant_id = $1
		  AND of.service_date = $2
		GROUP BY bucket_hour
		ORDER BY bucket_hour ASC`

	revenueTrendRows, err := r.pool.Query(ctx, revenueTrendQ, overview.RestaurantID, overview.Date)
	if err != nil {
		return err
	}
	defer revenueTrendRows.Close()

	overview.RevenueTrend = make([]LiveRevenueTrendPoint, 0, 24)
	for revenueTrendRows.Next() {
		var (
			hour  int
			point LiveRevenueTrendPoint
		)
		if err := revenueTrendRows.Scan(&hour, &point.Revenue, &point.OrdersCount); err != nil {
			return err
		}

		bucketTime := time.Date(2000, time.January, 1, hour, 0, 0, 0, time.UTC)
		point.BucketStart = bucketTime.Format("15:04")
		point.Label = bucketTime.Format("3 PM")
		overview.RevenueTrend = append(overview.RevenueTrend, point)
	}

	return revenueTrendRows.Err()
}
