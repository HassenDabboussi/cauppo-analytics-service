package analytics

import (
	"context"
	"time"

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
		Period:    period,
		StartDate: startDate,
		EndDate:   endDate,
	}

	if r == nil || r.pool == nil {
		return result, time.Time{}, nil
	}

	const q = `
		SELECT
			COALESCE(SUM(total_revenue), 0),
			COALESCE(SUM(orders_count), 0),
			COALESCE(SUM(served_count), 0),
			COALESCE(SUM(cancelled_count), 0),
			CASE WHEN SUM(orders_count) > 0
			     THEN SUM(total_revenue) / SUM(orders_count)
			     ELSE 0 END,
			MAX(updated_at)
		FROM analytics_daily_rollup
		WHERE restaurant_id = $1
		  AND date >= $2
		  AND date <= $3`

	var replicaAsOf *time.Time

	err := r.pool.QueryRow(ctx, q, restaurantID, startDate, endDate).Scan(
		&result.TotalRevenue,
		&result.OrdersCount,
		&result.ServedCount,
		&result.CancelledCount,
		&result.AverageOrderValue,
		&replicaAsOf,
	)
	if err != nil {
		return result, time.Now().UTC(), err
	}

	if replicaAsOf == nil {
		return result, time.Time{}, nil
	}

	return result, replicaAsOf.UTC(), nil
}
