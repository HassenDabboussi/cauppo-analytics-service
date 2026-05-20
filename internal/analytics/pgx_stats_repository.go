package analytics

import (
	"context"
	"fmt"
	"time"

	analyticsdb "github.com/cauppo/analytics-service/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgxManagerStatsRepository struct {
	pool *pgxpool.Pool
}

func NewPgxManagerStatsRepository(pool *pgxpool.Pool) *PgxManagerStatsRepository {
	return &PgxManagerStatsRepository{pool: pool}
}

func (r *PgxManagerStatsRepository) GetStats(ctx context.Context, restaurantID, period, startDate, endDate string) (StatsResult, time.Time, error) {
	result := StatsResult{
		Period:            period,
		StartDate:         startDate,
		EndDate:           endDate,
		OrdersByStatus:    map[string]int64{},
		RevenueByDay:      []StatsRevenueByDayPoint{},
		TopItems:          []StatsTopItem{},
		TopRevenueItems:   []StatsTopItem{},
		RevenueByCategory: []StatsRevenueByCategoryPoint{},
		OrdersByHour:      []StatsOrdersByHourPoint{},
		PeakHours:         []StatsPeakHourPoint{},
		PeakDays:          []StatsPeakDayPoint{},
		ExtrasRevenue:     []StatsExtraRevenuePoint{},
	}

	if r == nil || r.pool == nil {
		return result, time.Time{}, nil
	}

	replicaAsOf, err := analyticsdb.ReadReplicaSyncTimestamp(ctx, r.pool, "")
	if err != nil {
		return result, time.Time{}, err
	}

	if err := r.loadSummary(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadRevenueByDay(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadOrdersByStatus(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadTopItems(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadRevenueByCategory(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadOrdersByHour(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadPeakHours(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadPeakDays(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}
	if err := r.loadExtrasRevenue(ctx, &result, restaurantID, startDate, endDate); err != nil {
		return result, time.Time{}, err
	}

	if result.PeakHour == "" && len(result.PeakHours) > 0 {
		result.PeakHour = result.PeakHours[0].StartHour + " - " + result.PeakHours[0].EndHour
	}
	if result.PeakDay == "" && len(result.PeakDays) > 0 {
		result.PeakDay = result.PeakDays[0].Label
	}

	return result, replicaAsOf, nil
}

func (r *PgxManagerStatsRepository) loadSummary(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	if result == nil {
		return nil
	}

	const q = `
		SELECT
			COALESCE(SUM(total_revenue), 0),
			COALESCE(SUM(orders_count), 0),
			COALESCE(SUM(served_count), 0),
			COALESCE(SUM(cancelled_count), 0),
			CASE WHEN SUM(orders_count) > 0
			     THEN SUM(total_revenue) / SUM(orders_count)
			     ELSE 0 END
		FROM analytics_daily_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3`

	return r.pool.QueryRow(ctx, q, restaurantID, startDate, endDate).Scan(
		&result.TotalRevenue,
		&result.OrdersCount,
		&result.ServedCount,
		&result.CancelledCount,
		&result.AverageOrderValue,
	)
}

func (r *PgxManagerStatsRepository) loadRevenueByDay(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			date::text,
			COALESCE(total_revenue, 0),
			COALESCE(orders_count, 0)::bigint
		FROM analytics_daily_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		ORDER BY date ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var point StatsRevenueByDayPoint
		if err := rows.Scan(&point.Date, &point.Revenue, &point.OrdersCount); err != nil {
			return err
		}
		result.RevenueByDay = append(result.RevenueByDay, point)
	}

	return rows.Err()
}

func (r *PgxManagerStatsRepository) loadOrdersByStatus(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT status, COALESCE(SUM(orders_count), 0)::bigint
		FROM analytics_status_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		GROUP BY status`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			status string
			count  int64
		)
		if err := rows.Scan(&status, &count); err != nil {
			return err
		}
		result.OrdersByStatus[status] = count
	}

	return rows.Err()
}

func (r *PgxManagerStatsRepository) loadTopItems(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			menu_item_id,
			COALESCE(NULLIF(menu_item_name, ''), menu_item_id),
			COALESCE(SUM(ordered_count), 0)::bigint,
			COALESCE(SUM(revenue), 0)
		FROM analytics_item_stats
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		GROUP BY menu_item_id, menu_item_name`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := make([]StatsTopItem, 0, 16)
	for rows.Next() {
		var item StatsTopItem
		if err := rows.Scan(&item.MenuItemID, &item.Name, &item.OrderedCount, &item.Revenue); err != nil {
			return err
		}
		if result.OrdersCount > 0 {
			item.PercentageOfOrders = (float64(item.OrderedCount) / float64(result.OrdersCount)) * 100
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	result.TopItems = topItemsByCount(items, 5)
	result.TopRevenueItems = topItemsByRevenue(items, 5)

	return nil
}

func (r *PgxManagerStatsRepository) loadRevenueByCategory(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			category_id,
			category_name,
			COALESCE(SUM(revenue), 0)
		FROM analytics_category_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		GROUP BY category_id, category_name
		ORDER BY COALESCE(SUM(revenue), 0) DESC, category_name ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var point StatsRevenueByCategoryPoint
		if err := rows.Scan(&point.CategoryID, &point.Name, &point.Revenue); err != nil {
			return err
		}
		if result.TotalRevenue > 0 {
			point.Percentage = (point.Revenue / result.TotalRevenue) * 100
		}
		result.RevenueByCategory = append(result.RevenueByCategory, point)
	}

	return rows.Err()
}

func (r *PgxManagerStatsRepository) loadOrdersByHour(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			hour,
			COALESCE(SUM(orders_count), 0)::bigint
		FROM analytics_hourly_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		GROUP BY hour
		ORDER BY hour ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			hour  int
			count int64
		)
		if err := rows.Scan(&hour, &count); err != nil {
			return err
		}
		result.OrdersByHour = append(result.OrdersByHour, StatsOrdersByHourPoint{
			Hour:        formatHourLabel(hour),
			OrdersCount: count,
		})
	}

	return rows.Err()
}

func (r *PgxManagerStatsRepository) loadPeakHours(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			hour,
			COALESCE(SUM(revenue), 0),
			COALESCE(SUM(orders_count), 0)::bigint
		FROM analytics_hourly_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		GROUP BY hour
		ORDER BY COALESCE(SUM(revenue), 0) DESC, COALESCE(SUM(orders_count), 0) DESC, hour ASC
		LIMIT 5`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			hour  int
			point StatsPeakHourPoint
		)
		if err := rows.Scan(&hour, &point.Revenue, &point.OrdersCount); err != nil {
			return err
		}
		point.StartHour = formatHourLabel(hour)
		point.EndHour = formatHourLabel((hour + 1) % 24)
		result.PeakHours = append(result.PeakHours, point)
	}

	return rows.Err()
}

func (r *PgxManagerStatsRepository) loadPeakDays(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			date::text,
			COALESCE(total_revenue, 0),
			COALESCE(orders_count, 0)::bigint
		FROM analytics_daily_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		ORDER BY COALESCE(total_revenue, 0) DESC, COALESCE(orders_count, 0) DESC, date DESC
		LIMIT 7`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			point     StatsPeakDayPoint
			dateValue time.Time
		)
		if err := rows.Scan(&point.Date, &point.Revenue, &point.OrdersCount); err != nil {
			return err
		}
		dateValue, err = time.Parse("2006-01-02", point.Date)
		if err != nil {
			return fmt.Errorf("parse peak day date %q: %w", point.Date, err)
		}
		point.Label = dateValue.Format("Mon Jan 2")
		result.PeakDays = append(result.PeakDays, point)
	}

	return rows.Err()
}

func (r *PgxManagerStatsRepository) loadExtrasRevenue(ctx context.Context, result *StatsResult, restaurantID, startDate, endDate string) error {
	const q = `
		SELECT
			extra_id,
			extra_name,
			COALESCE(SUM(revenue), 0),
			COALESCE(SUM(ordered_count), 0)::bigint
		FROM analytics_extra_stats
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3
		GROUP BY extra_id, extra_name
		ORDER BY COALESCE(SUM(revenue), 0) DESC, extra_name ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()

	totalExtrasRevenue := 0.0
	points := make([]StatsExtraRevenuePoint, 0, 16)
	for rows.Next() {
		var point StatsExtraRevenuePoint
		if err := rows.Scan(&point.ExtraID, &point.Name, &point.Revenue, &point.Quantity); err != nil {
			return err
		}
		totalExtrasRevenue += point.Revenue
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for index := range points {
		if totalExtrasRevenue > 0 {
			points[index].Percentage = (points[index].Revenue / totalExtrasRevenue) * 100
		}
	}
	result.ExtrasRevenue = points

	return nil
}

func topItemsByCount(items []StatsTopItem, limit int) []StatsTopItem {
	cloned := append([]StatsTopItem(nil), items...)
	sortStatsTopItems(cloned, func(left StatsTopItem, right StatsTopItem) bool {
		if left.OrderedCount == right.OrderedCount {
			if left.Revenue == right.Revenue {
				return left.Name < right.Name
			}
			return left.Revenue > right.Revenue
		}
		return left.OrderedCount > right.OrderedCount
	})
	return limitStatsTopItems(cloned, limit)
}

func topItemsByRevenue(items []StatsTopItem, limit int) []StatsTopItem {
	cloned := append([]StatsTopItem(nil), items...)
	sortStatsTopItems(cloned, func(left StatsTopItem, right StatsTopItem) bool {
		if left.Revenue == right.Revenue {
			if left.OrderedCount == right.OrderedCount {
				return left.Name < right.Name
			}
			return left.OrderedCount > right.OrderedCount
		}
		return left.Revenue > right.Revenue
	})
	return limitStatsTopItems(cloned, limit)
}

func sortStatsTopItems(items []StatsTopItem, less func(left StatsTopItem, right StatsTopItem) bool) {
	for index := 0; index < len(items); index++ {
		for other := index + 1; other < len(items); other++ {
			if less(items[other], items[index]) {
				items[index], items[other] = items[other], items[index]
			}
		}
	}
}

func limitStatsTopItems(items []StatsTopItem, limit int) []StatsTopItem {
	if limit <= 0 || len(items) <= limit {
		return items
	}
	return items[:limit]
}

func formatHourLabel(hour int) string {
	normalized := hour % 24
	if normalized < 0 {
		normalized += 24
	}

	point := time.Date(2000, time.January, 1, normalized, 0, 0, 0, time.UTC)
	return point.Format("3 PM")
}
