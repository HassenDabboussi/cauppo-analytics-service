package analytics

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgxManagerRollupRepository struct {
	pool *pgxpool.Pool
}

func NewPgxManagerRollupRepository(pool *pgxpool.Pool) *PgxManagerRollupRepository {
	return &PgxManagerRollupRepository{pool: pool}
}

func (r *PgxManagerRollupRepository) GetDailyRollup(ctx context.Context, restaurantID, date string) (DailyRollup, bool, error) {
	if r == nil || r.pool == nil {
		return DailyRollup{}, false, nil
	}

	const q = `
		SELECT restaurant_id::text, date::text, total_revenue, orders_count, served_count,
		       cancelled_count, average_order_value, peak_hour, updated_at
		FROM analytics_daily_rollup
		WHERE restaurant_id = $1 AND date = $2
		LIMIT 1`

	var (
		rollup   DailyRollup
		peakHour *int16
	)

	err := r.pool.QueryRow(ctx, q, restaurantID, date).Scan(
		&rollup.RestaurantID,
		&rollup.Date,
		&rollup.TotalRevenue,
		&rollup.OrdersCount,
		&rollup.ServedCount,
		&rollup.CancelledCount,
		&rollup.AverageOrderValue,
		&peakHour,
		&rollup.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DailyRollup{}, false, nil
	}
	if err != nil {
		return DailyRollup{}, false, err
	}

	rollup.PeakHour = -1
	if peakHour != nil {
		rollup.PeakHour = int(*peakHour)
	}

	return rollup, true, nil
}
