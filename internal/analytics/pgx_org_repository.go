package analytics

import (
	"context"

	analyticsdb "github.com/cauppo/analytics-service/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgxOwnerAggregateRepository struct {
	pool *pgxpool.Pool
}

func NewPgxOwnerAggregateRepository(pool *pgxpool.Pool) *PgxOwnerAggregateRepository {
	return &PgxOwnerAggregateRepository{pool: pool}
}

func (r *PgxOwnerAggregateRepository) GetOrgOverview(ctx context.Context, organizationID, date string) (OrgOverview, bool, error) {
	if r == nil || r.pool == nil {
		return OrgOverview{}, false, nil
	}

	replicaAsOf, err := analyticsdb.ReadReplicaSyncTimestamp(ctx, r.pool, "")
	if err != nil {
		return OrgOverview{}, false, err
	}

	const restaurantCountQ = `
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE is_active)::int
		FROM analytics_restaurants
		WHERE organization_id = $1`

	var (
		totalRestaurants  int
		activeRestaurants int
	)
	if err := r.pool.QueryRow(ctx, restaurantCountQ, organizationID).Scan(&totalRestaurants, &activeRestaurants); err != nil {
		return OrgOverview{}, false, err
	}
	if totalRestaurants == 0 {
		return OrgOverview{}, false, nil
	}

	const aggregateQ = `
		WITH active_staff AS (
			SELECT restaurant_id, COUNT(*)::bigint AS active_staff_count
			FROM analytics_staff_members
			WHERE organization_id = $1 AND is_active = TRUE
			GROUP BY restaurant_id
		),
		latest_hour AS (
			SELECT DISTINCT ON (restaurant_id)
				restaurant_id,
				active_orders_count::bigint AS active_orders_count
			FROM analytics_hourly_rollup
			WHERE organization_id = $1
			  AND date = $2
			ORDER BY restaurant_id, hour DESC
		),
		feedback AS (
			SELECT
				restaurant_id,
				average_rating
			FROM analytics_feedback_daily_rollup
			WHERE organization_id = $1
			  AND date = $2
		)
		SELECT
			COALESCE(SUM(COALESCE(dr.total_revenue, 0)), 0),
			COALESCE(SUM(COALESCE(dr.orders_count, 0)), 0),
			CASE WHEN SUM(COALESCE(dr.orders_count, 0)) > 0
			     THEN SUM(COALESCE(dr.total_revenue, 0)) / SUM(COALESCE(dr.orders_count, 0))
			     ELSE 0 END,
			COALESCE(SUM(COALESCE(lh.active_orders_count, 0)), 0),
			COALESCE(SUM(COALESCE(dr.served_count, 0)), 0),
			COALESCE(SUM(COALESCE(st.active_staff_count, 0)), 0),
			COALESCE(AVG(NULLIF(fb.average_rating, 0)), 0)
		FROM analytics_restaurants rs
		LEFT JOIN analytics_daily_rollup dr
			ON dr.restaurant_id = rs.restaurant_id
		   AND dr.date = $2
		LEFT JOIN active_staff st
			ON st.restaurant_id = rs.restaurant_id
		LEFT JOIN latest_hour lh
			ON lh.restaurant_id = rs.restaurant_id
		LEFT JOIN feedback fb
			ON fb.restaurant_id = rs.restaurant_id
		WHERE rs.organization_id = $1
		  AND rs.is_active = TRUE`

	var agg OrgAggregatedMetrics
	if err := r.pool.QueryRow(ctx, aggregateQ, organizationID, date).Scan(
		&agg.TodayRevenue,
		&agg.TodayOrdersCount,
		&agg.TodayAverageOrder,
		&agg.ActiveOrdersCount,
		&agg.ServedOrdersCount,
		&agg.ActiveStaffCount,
		&agg.AverageRating,
	); err != nil {
		return OrgOverview{}, false, err
	}
	agg.TotalStaff = int(agg.ActiveStaffCount)

	const revenueTrendQ = `
		SELECT
			dr.date::text,
			COALESCE(SUM(dr.total_revenue), 0)
		FROM analytics_daily_rollup dr
		JOIN analytics_restaurants rs
		  ON rs.restaurant_id = dr.restaurant_id
		WHERE rs.organization_id = $1
		  AND dr.date >= ($2::date - INTERVAL '6 days')
		  AND dr.date <= $2::date
		GROUP BY dr.date
		ORDER BY dr.date ASC`

	rows, err := r.pool.Query(ctx, revenueTrendQ, organizationID, date)
	if err != nil {
		return OrgOverview{}, false, err
	}
	defer rows.Close()

	agg.RevenueTrend = make([]RevenueTrendPoint, 0, 7)
	for rows.Next() {
		var point RevenueTrendPoint
		if err := rows.Scan(&point.Date, &point.Revenue); err != nil {
			return OrgOverview{}, false, err
		}
		agg.RevenueTrend = append(agg.RevenueTrend, point)
	}
	if err := rows.Err(); err != nil {
		return OrgOverview{}, false, err
	}

	const byRestaurantQ = `
		WITH active_staff AS (
			SELECT restaurant_id, COUNT(*)::bigint AS active_staff_count
			FROM analytics_staff_members
			WHERE organization_id = $1 AND is_active = TRUE
			GROUP BY restaurant_id
		),
		latest_hour AS (
			SELECT DISTINCT ON (restaurant_id)
				restaurant_id,
				active_orders_count::bigint AS active_orders_count
			FROM analytics_hourly_rollup
			WHERE organization_id = $1
			  AND date = $2
			ORDER BY restaurant_id, hour DESC
		),
		feedback AS (
			SELECT
				restaurant_id,
				average_rating
			FROM analytics_feedback_daily_rollup
			WHERE organization_id = $1
			  AND date = $2
		)
		SELECT
			rs.restaurant_id,
			rs.name,
			COALESCE(dr.total_revenue, 0),
			COALESCE(dr.orders_count, 0),
			COALESCE(lh.active_orders_count, 0),
			COALESCE(st.active_staff_count, 0),
			COALESCE(fb.average_rating, 0)
		FROM analytics_restaurants rs
		LEFT JOIN analytics_daily_rollup dr
			ON dr.restaurant_id = rs.restaurant_id
		   AND dr.date = $2
		LEFT JOIN active_staff st
			ON st.restaurant_id = rs.restaurant_id
		LEFT JOIN latest_hour lh
			ON lh.restaurant_id = rs.restaurant_id
		LEFT JOIN feedback fb
			ON fb.restaurant_id = rs.restaurant_id
		WHERE rs.organization_id = $1
		  AND rs.is_active = TRUE
		ORDER BY COALESCE(dr.total_revenue, 0) DESC, rs.name ASC`

	restaurantRows, err := r.pool.Query(ctx, byRestaurantQ, organizationID, date)
	if err != nil {
		return OrgOverview{}, false, err
	}
	defer restaurantRows.Close()

	byRestaurant := make([]RestaurantSummary, 0, activeRestaurants)
	for restaurantRows.Next() {
		var summary RestaurantSummary
		if err := restaurantRows.Scan(
			&summary.RestaurantID,
			&summary.Name,
			&summary.TodayRevenue,
			&summary.TodayOrdersCount,
			&summary.ActiveOrdersCount,
			&summary.ActiveStaffCount,
			&summary.AverageRating,
		); err != nil {
			return OrgOverview{}, false, err
		}
		byRestaurant = append(byRestaurant, summary)
	}
	if err := restaurantRows.Err(); err != nil {
		return OrgOverview{}, false, err
	}

	const recentActivityQ = `
		SELECT
			ra.id::text,
			ra.restaurant_id,
			rs.name,
			ra.activity_type,
			ra.title,
			ra.occurred_at
		FROM analytics_recent_activity ra
		JOIN analytics_restaurants rs
		  ON rs.restaurant_id = ra.restaurant_id
		WHERE ra.organization_id = $1
		ORDER BY ra.occurred_at DESC, ra.id DESC
		LIMIT 20`

	activityRows, err := r.pool.Query(ctx, recentActivityQ, organizationID)
	if err != nil {
		return OrgOverview{}, false, err
	}
	defer activityRows.Close()

	recentActivity := make([]RecentActivityEntry, 0, 20)
	for activityRows.Next() {
		var activity RecentActivityEntry
		if err := activityRows.Scan(
			&activity.ActivityID,
			&activity.RestaurantID,
			&activity.RestaurantName,
			&activity.Type,
			&activity.Description,
			&activity.OccurredAt,
		); err != nil {
			return OrgOverview{}, false, err
		}
		recentActivity = append(recentActivity, activity)
	}
	if err := activityRows.Err(); err != nil {
		return OrgOverview{}, false, err
	}

	overview := OrgOverview{
		OrganizationID:    organizationID,
		Date:              date,
		TotalRestaurants:  totalRestaurants,
		ActiveRestaurants: activeRestaurants,
		Aggregated:        agg,
		ByRestaurant:      byRestaurant,
		RecentActivity:    recentActivity,
		CapturedAt:        replicaAsOf,
	}

	return overview, true, nil
}
