package analytics

import (
	"context"
	"time"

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

	const countQ = `
		SELECT COUNT(*)
		FROM analytics_daily_rollup adr
		JOIN restaurants rs ON rs.id = adr.restaurant_id
		WHERE rs.organization_id = $1 AND adr.date = $2`

	var count int
	if err := r.pool.QueryRow(ctx, countQ, organizationID, date).Scan(&count); err != nil {
		return OrgOverview{}, false, err
	}
	if count == 0 {
		return OrgOverview{}, false, nil
	}

	const aggQ = `
		SELECT
			COUNT(DISTINCT adr.restaurant_id),
			COALESCE(SUM(adr.total_revenue), 0),
			COALESCE(SUM(adr.orders_count), 0),
			COALESCE(SUM(adr.served_count), 0),
			CASE WHEN SUM(adr.orders_count) > 0
			     THEN SUM(adr.total_revenue) / SUM(adr.orders_count)
			     ELSE 0 END
		FROM analytics_daily_rollup adr
		JOIN restaurants rs ON rs.id = adr.restaurant_id
		WHERE rs.organization_id = $1 AND adr.date = $2`

	var (
		totalRestaurants int
		agg              OrgAggregatedMetrics
	)

	if err := r.pool.QueryRow(ctx, aggQ, organizationID, date).Scan(
		&totalRestaurants,
		&agg.TodayRevenue,
		&agg.TodayOrdersCount,
		&agg.ServedOrdersCount,
		&agg.TodayAverageOrder,
	); err != nil {
		return OrgOverview{}, false, err
	}

	overview := OrgOverview{
		OrganizationID:    organizationID,
		Date:              date,
		TotalRestaurants:  totalRestaurants,
		ActiveRestaurants: totalRestaurants,
		Aggregated:        agg,
		CapturedAt:        time.Now().UTC(),
	}

	return overview, true, nil
}
