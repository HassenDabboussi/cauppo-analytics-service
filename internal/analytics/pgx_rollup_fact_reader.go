package analytics

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PgxRollupFactReader struct {
	pool *pgxpool.Pool
}

func NewPgxRollupFactReader(pool *pgxpool.Pool) *PgxRollupFactReader {
	return &PgxRollupFactReader{pool: pool}
}

func (r *PgxRollupFactReader) ListOrderFactsByServiceDate(ctx context.Context, restaurantID string, serviceDate string) ([]RollupOrderFact, error) {
	if r == nil || r.pool == nil {
		return []RollupOrderFact{}, nil
	}

	const q = `
		SELECT
			order_id,
			organization_id,
			restaurant_id,
			service_date::text,
			EXTRACT(HOUR FROM occurred_at)::int,
			status,
			total_amount
		FROM analytics_order_facts
		WHERE restaurant_id = $1
		  AND service_date = $2
		ORDER BY occurred_at ASC, order_id ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, serviceDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]RollupOrderFact, 0)
	for rows.Next() {
		var record RollupOrderFact
		if err := rows.Scan(
			&record.OrderID,
			&record.OrganizationID,
			&record.RestaurantID,
			&record.ServiceDate,
			&record.OccurredHour,
			&record.Status,
			&record.TotalAmount,
		); err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	return records, rows.Err()
}

func (r *PgxRollupFactReader) ListOrderItemFactsByServiceDate(ctx context.Context, restaurantID string, serviceDate string) ([]RollupOrderItemFact, error) {
	if r == nil || r.pool == nil {
		return []RollupOrderItemFact{}, nil
	}

	const q = `
		SELECT
			ifs.organization_id,
			ifs.restaurant_id,
			ifs.menu_item_id,
			ifs.menu_item_name,
			ifs.category_id,
			ifs.category_name,
			ifs.quantity,
			ifs.line_total
		FROM analytics_order_item_facts ifs
		JOIN analytics_order_facts ofs
		  ON ofs.order_id = ifs.order_id
		WHERE ifs.restaurant_id = $1
		  AND ofs.service_date = $2
		ORDER BY ifs.created_at ASC, ifs.menu_item_id ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, serviceDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]RollupOrderItemFact, 0)
	for rows.Next() {
		var record RollupOrderItemFact
		if err := rows.Scan(
			&record.OrganizationID,
			&record.RestaurantID,
			&record.MenuItemID,
			&record.MenuItemName,
			&record.CategoryID,
			&record.CategoryName,
			&record.Quantity,
			&record.LineTotal,
		); err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	return records, rows.Err()
}

func (r *PgxRollupFactReader) ListOrderExtraFactsByServiceDate(ctx context.Context, restaurantID string, serviceDate string) ([]RollupOrderExtraFact, error) {
	if r == nil || r.pool == nil {
		return []RollupOrderExtraFact{}, nil
	}

	const q = `
		SELECT
			efs.organization_id,
			efs.restaurant_id,
			efs.extra_id,
			efs.extra_name,
			efs.quantity,
			efs.total_price
		FROM analytics_order_extra_facts efs
		JOIN analytics_order_facts ofs
		  ON ofs.order_id = efs.order_id
		WHERE efs.restaurant_id = $1
		  AND ofs.service_date = $2
		ORDER BY efs.created_at ASC, efs.extra_id ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID, serviceDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]RollupOrderExtraFact, 0)
	for rows.Next() {
		var record RollupOrderExtraFact
		if err := rows.Scan(
			&record.OrganizationID,
			&record.RestaurantID,
			&record.ExtraID,
			&record.ExtraName,
			&record.Quantity,
			&record.TotalPrice,
		); err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	return records, rows.Err()
}

func (r *PgxRollupFactReader) ListOrderFactsForRestaurant(ctx context.Context, restaurantID string) ([]DailyFinalizerOrderFact, error) {
	if r == nil || r.pool == nil {
		return []DailyFinalizerOrderFact{}, nil
	}

	const q = `
		SELECT
			organization_id,
			restaurant_id,
			occurred_at,
			status,
			total_amount
		FROM analytics_order_facts
		WHERE restaurant_id = $1
		ORDER BY occurred_at ASC, order_id ASC`

	rows, err := r.pool.Query(ctx, q, restaurantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]DailyFinalizerOrderFact, 0)
	for rows.Next() {
		var record DailyFinalizerOrderFact
		if err := rows.Scan(
			&record.OrganizationID,
			&record.RestaurantID,
			&record.OccurredAt,
			&record.Status,
			&record.TotalAmount,
		); err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	return records, rows.Err()
}
