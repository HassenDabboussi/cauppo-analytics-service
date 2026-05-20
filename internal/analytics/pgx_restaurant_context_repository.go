package analytics

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgxRestaurantContextRepository struct {
	pool *pgxpool.Pool
}

func NewPgxRestaurantContextRepository(pool *pgxpool.Pool) *PgxRestaurantContextRepository {
	return &PgxRestaurantContextRepository{pool: pool}
}

func (r *PgxRestaurantContextRepository) GetRestaurantAnalyticsContext(ctx context.Context, restaurantID string) (RestaurantAnalyticsContext, bool, error) {
	if r == nil || r.pool == nil {
		return RestaurantAnalyticsContext{}, false, nil
	}

	const q = `
		SELECT organization_id, restaurant_id, name, timezone, service_mode
		FROM analytics_restaurants
		WHERE restaurant_id = $1
		LIMIT 1`

	var record RestaurantAnalyticsContext
	err := r.pool.QueryRow(ctx, q, restaurantID).Scan(
		&record.OrganizationID,
		&record.RestaurantID,
		&record.RestaurantName,
		&record.Timezone,
		&record.ServiceMode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return RestaurantAnalyticsContext{}, false, nil
	}
	if err != nil {
		return RestaurantAnalyticsContext{}, false, err
	}

	return record, true, nil
}
