package analytics

import (
	"bytes"
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pgxExecer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

type ProcessedEventRecord struct {
	EventID        string
	EventType      string
	Source         string
	OrganizationID string
	RestaurantID   string
	TraceID        string
}

type RestaurantProjectionRecord struct {
	RestaurantID   string
	OrganizationID string
	Name           string
	Timezone       string
	ServiceMode    string
	IsActive       bool
	LastEventID    string
}

type StaffProjectionRecord struct {
	StaffAssignmentID string
	OrganizationID    string
	RestaurantID      string
	UserID            string
	FullName          string
	Role              string
	EmploymentStatus  string
	IsActive          bool
}

type MenuItemProjectionRecord struct {
	MenuItemID   string
	RestaurantID string
	CategoryID   string
	CategoryName string
	Name         string
	Description  string
	Price        float64
	ImageURL     *string
	ExtraIDsJSON []byte
	IsActive     bool
}

type ExtraProjectionRecord struct {
	ExtraID      string
	RestaurantID string
	Name         string
	Price        float64
	IsActive     bool
}

type OrderFactRecord struct {
	OrderID        string
	OrganizationID string
	RestaurantID   string
	ServiceDate    string
	OccurredAt     time.Time
	PaidAt         *time.Time
	CancelledAt    *time.Time
	ServedAt       *time.Time
	ServiceMode    string
	TableID        string
	TableNumber    string
	GuestCount     int
	Subtotal       float64
	DiscountAmount float64
	TotalAmount    float64
	Status         string
	PaymentStatus  string
	SourceEventID  string
}

type OrderItemFactRecord struct {
	OrderID        string
	OrganizationID string
	RestaurantID   string
	MenuItemID     string
	MenuItemName   string
	CategoryID     string
	CategoryName   string
	Quantity       int
	UnitPrice      float64
	LineSubtotal   float64
	LineTotal      float64
}

type OrderExtraFactRecord struct {
	OrderID        string
	OrganizationID string
	RestaurantID   string
	MenuItemID     string
	ExtraID        string
	ExtraName      string
	Quantity       int
	UnitPrice      float64
	TotalPrice     float64
}

type RecentOrderRecord struct {
	OrderID        string
	OrganizationID string
	RestaurantID   string
	TableID        string
	TableNumber    string
	GuestCount     int
	Status         string
	TotalAmount    float64
	ItemCount      int
	CreatedAt      time.Time
}

type RecentActivityRecord struct {
	ActivityType   string
	OrganizationID string
	RestaurantID   string
	EntityID       string
	Title          string
	DetailsJSON    []byte
	OccurredAt     time.Time
}

type ReplicaSyncStateRecord struct {
	SyncName             string
	PrimaryHighWatermark *time.Time
	ReplicaHighWatermark *time.Time
	LastSyncedAt         *time.Time
	Status               string
	DetailsJSON          []byte
}

type DailyRollupWriteRecord struct {
	RestaurantID      string
	OrganizationID    string
	Date              string
	RestaurantName    string
	Timezone          string
	ServiceMode       string
	TotalRevenue      float64
	OrdersCount       int
	ServedCount       int
	CancelledCount    int
	AverageOrderValue float64
	PeakHour          *int
}

type HourlyRollupWriteRecord struct {
	RestaurantID         string
	OrganizationID       string
	Date                 string
	Hour                 int
	Revenue              float64
	OrdersCount          int
	ActiveOrdersCount    int
	ServedOrdersCount    int
	CancelledOrdersCount int
}

type ItemStatsWriteRecord struct {
	RestaurantID   string
	OrganizationID string
	MenuItemID     string
	MenuItemName   string
	CategoryID     string
	CategoryName   string
	Date           string
	OrderedCount   int
	Revenue        float64
}

type CategoryRollupWriteRecord struct {
	RestaurantID   string
	OrganizationID string
	CategoryID     string
	CategoryName   string
	Date           string
	OrderedCount   int
	Revenue        float64
}

type ExtraStatsWriteRecord struct {
	RestaurantID   string
	OrganizationID string
	ExtraID        string
	ExtraName      string
	Date           string
	OrderedCount   int
	Revenue        float64
}

type StatusRollupWriteRecord struct {
	RestaurantID   string
	OrganizationID string
	Date           string
	Status         string
	OrdersCount    int
	Revenue        float64
}

type FeedbackDailyRollupWriteRecord struct {
	RestaurantID   string
	OrganizationID string
	Date           string
	FeedbackCount  int
	RatingSum      int
	AverageRating  float64
	CommentsCount  int
	Rating1Count   int
	Rating2Count   int
	Rating3Count   int
	Rating4Count   int
	Rating5Count   int
}

type FeedbackSubmissionRecord struct {
	RestaurantID   string
	OrganizationID string
	Date           string
	Rating         int
	CommentPresent bool
}

type ProjectionWriteRepository interface {
	RecordProcessedEvent(ctx context.Context, record ProcessedEventRecord) error
	ClaimProcessedEvent(ctx context.Context, record ProcessedEventRecord) (bool, error)
	UpsertRestaurantProjection(ctx context.Context, record RestaurantProjectionRecord) error
	UpsertStaffProjection(ctx context.Context, record StaffProjectionRecord) error
	UpsertMenuItemProjection(ctx context.Context, record MenuItemProjectionRecord) error
	UpsertExtraProjection(ctx context.Context, record ExtraProjectionRecord) error
	UpsertOrderFact(ctx context.Context, record OrderFactRecord) error
	InsertOrderItemFact(ctx context.Context, record OrderItemFactRecord) error
	InsertOrderExtraFact(ctx context.Context, record OrderExtraFactRecord) error
	UpsertRecentOrder(ctx context.Context, record RecentOrderRecord) error
	AppendRecentActivity(ctx context.Context, record RecentActivityRecord) error
	UpsertReplicaSyncState(ctx context.Context, record ReplicaSyncStateRecord) error
	UpsertDailyRollup(ctx context.Context, record DailyRollupWriteRecord) error
	UpsertHourlyRollup(ctx context.Context, record HourlyRollupWriteRecord) error
	UpsertItemStats(ctx context.Context, record ItemStatsWriteRecord) error
	UpsertCategoryRollup(ctx context.Context, record CategoryRollupWriteRecord) error
	UpsertExtraStats(ctx context.Context, record ExtraStatsWriteRecord) error
	UpsertStatusRollup(ctx context.Context, record StatusRollupWriteRecord) error
	UpsertFeedbackDailyRollup(ctx context.Context, record FeedbackDailyRollupWriteRecord) error
	IncrementFeedbackDailyRollup(ctx context.Context, record FeedbackSubmissionRecord) error
}

type PgxProjectionWriteRepository struct {
	execer pgxExecer
}

func NewPgxProjectionWriteRepository(pool *pgxpool.Pool) *PgxProjectionWriteRepository {
	return &PgxProjectionWriteRepository{execer: pool}
}

func newPgxProjectionWriteRepositoryWithExecer(execer pgxExecer) *PgxProjectionWriteRepository {
	return &PgxProjectionWriteRepository{execer: execer}
}

func (r *PgxProjectionWriteRepository) RecordProcessedEvent(ctx context.Context, record ProcessedEventRecord) error {
	_, err := r.ClaimProcessedEvent(ctx, record)
	return err
}

func (r *PgxProjectionWriteRepository) ClaimProcessedEvent(ctx context.Context, record ProcessedEventRecord) (bool, error) {
	if r == nil || r.execer == nil {
		return false, nil
	}

	const q = `
		INSERT INTO analytics_events_processed (
			event_id, event_type, source, organization_id, restaurant_id, trace_id
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (event_id) DO NOTHING`

	result, err := r.execer.Exec(ctx, q,
		record.EventID,
		record.EventType,
		record.Source,
		nullIfEmpty(record.OrganizationID),
		nullIfEmpty(record.RestaurantID),
		nullIfEmpty(record.TraceID),
	)
	if err != nil {
		return false, err
	}

	return result.RowsAffected() > 0, nil
}

func (r *PgxProjectionWriteRepository) UpsertRestaurantProjection(ctx context.Context, record RestaurantProjectionRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_restaurants (
			restaurant_id, organization_id, name, timezone, service_mode, is_active, last_event_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (restaurant_id) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    name = EXCLUDED.name,
		    timezone = EXCLUDED.timezone,
		    service_mode = EXCLUDED.service_mode,
		    is_active = EXCLUDED.is_active,
		    last_event_id = EXCLUDED.last_event_id,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.RestaurantID,
		record.OrganizationID,
		record.Name,
		record.Timezone,
		record.ServiceMode,
		record.IsActive,
		nullIfEmpty(record.LastEventID),
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertStaffProjection(ctx context.Context, record StaffProjectionRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_staff_members (
			staff_assignment_id, organization_id, restaurant_id, user_id, full_name, role, employment_status, is_active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (staff_assignment_id) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    restaurant_id = EXCLUDED.restaurant_id,
		    user_id = EXCLUDED.user_id,
		    full_name = EXCLUDED.full_name,
		    role = EXCLUDED.role,
		    employment_status = EXCLUDED.employment_status,
		    is_active = EXCLUDED.is_active,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.StaffAssignmentID,
		record.OrganizationID,
		record.RestaurantID,
		record.UserID,
		record.FullName,
		record.Role,
		record.EmploymentStatus,
		record.IsActive,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertMenuItemProjection(ctx context.Context, record MenuItemProjectionRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	extraIDsJSON := normalizeJSONArray(record.ExtraIDsJSON)

	const q = `
		INSERT INTO analytics_menu_items (
			menu_item_id, restaurant_id, category_id, category_name, name, description, price, image_url, extra_ids, is_active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10)
		ON CONFLICT (menu_item_id) DO UPDATE
		SET restaurant_id = EXCLUDED.restaurant_id,
		    category_id = EXCLUDED.category_id,
		    category_name = EXCLUDED.category_name,
		    name = EXCLUDED.name,
		    description = EXCLUDED.description,
		    price = EXCLUDED.price,
		    image_url = EXCLUDED.image_url,
		    extra_ids = EXCLUDED.extra_ids,
		    is_active = EXCLUDED.is_active,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.MenuItemID,
		record.RestaurantID,
		record.CategoryID,
		record.CategoryName,
		record.Name,
		record.Description,
		record.Price,
		record.ImageURL,
		extraIDsJSON,
		record.IsActive,
	)
	return err
}

func normalizeJSONArray(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []byte("[]")
	}

	return trimmed
}

func (r *PgxProjectionWriteRepository) UpsertExtraProjection(ctx context.Context, record ExtraProjectionRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_extras (
			extra_id, restaurant_id, name, price, is_active
		) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (extra_id) DO UPDATE
		SET restaurant_id = EXCLUDED.restaurant_id,
		    name = EXCLUDED.name,
		    price = EXCLUDED.price,
		    is_active = EXCLUDED.is_active,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.ExtraID,
		record.RestaurantID,
		record.Name,
		record.Price,
		record.IsActive,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertOrderFact(ctx context.Context, record OrderFactRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_order_facts (
			order_id, organization_id, restaurant_id, service_date, occurred_at, paid_at, cancelled_at, served_at,
			service_mode, table_id, table_number, guest_count, subtotal, discount_amount, total_amount, status,
			payment_status, source_event_id
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11, $12, $13, $14, $15, $16,
			$17, $18
		)
		ON CONFLICT (order_id) DO UPDATE
		SET organization_id = COALESCE(NULLIF(EXCLUDED.organization_id, ''), analytics_order_facts.organization_id),
		    restaurant_id = COALESCE(NULLIF(EXCLUDED.restaurant_id, ''), analytics_order_facts.restaurant_id),
		    service_date = analytics_order_facts.service_date,
		    occurred_at = LEAST(analytics_order_facts.occurred_at, EXCLUDED.occurred_at),
		    paid_at = COALESCE(EXCLUDED.paid_at, analytics_order_facts.paid_at),
		    cancelled_at = COALESCE(EXCLUDED.cancelled_at, analytics_order_facts.cancelled_at),
		    served_at = COALESCE(EXCLUDED.served_at, analytics_order_facts.served_at),
		    service_mode = COALESCE(NULLIF(EXCLUDED.service_mode, ''), analytics_order_facts.service_mode),
		    table_id = COALESCE(NULLIF(EXCLUDED.table_id, ''), analytics_order_facts.table_id),
		    table_number = COALESCE(NULLIF(EXCLUDED.table_number, ''), analytics_order_facts.table_number),
		    guest_count = CASE
		        WHEN EXCLUDED.guest_count <= 0 THEN analytics_order_facts.guest_count
		        ELSE EXCLUDED.guest_count
		    END,
		    subtotal = CASE
		        WHEN EXCLUDED.subtotal = 0 AND analytics_order_facts.subtotal <> 0 THEN analytics_order_facts.subtotal
		        ELSE EXCLUDED.subtotal
		    END,
		    discount_amount = CASE
		        WHEN EXCLUDED.discount_amount = 0 AND analytics_order_facts.discount_amount <> 0 THEN analytics_order_facts.discount_amount
		        ELSE EXCLUDED.discount_amount
		    END,
		    total_amount = CASE
		        WHEN EXCLUDED.total_amount = 0 AND analytics_order_facts.total_amount <> 0 THEN analytics_order_facts.total_amount
		        ELSE EXCLUDED.total_amount
		    END,
		    status = EXCLUDED.status,
		    payment_status = COALESCE(NULLIF(EXCLUDED.payment_status, ''), analytics_order_facts.payment_status),
		    source_event_id = EXCLUDED.source_event_id,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.OrderID,
		record.OrganizationID,
		record.RestaurantID,
		record.ServiceDate,
		record.OccurredAt,
		record.PaidAt,
		record.CancelledAt,
		record.ServedAt,
		nullIfEmpty(record.ServiceMode),
		nullIfEmpty(record.TableID),
		nullIfEmpty(record.TableNumber),
		record.GuestCount,
		record.Subtotal,
		record.DiscountAmount,
		record.TotalAmount,
		record.Status,
		nullIfEmpty(record.PaymentStatus),
		nullIfEmpty(record.SourceEventID),
	)
	return err
}

func (r *PgxProjectionWriteRepository) InsertOrderItemFact(ctx context.Context, record OrderItemFactRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_order_item_facts (
			order_id, organization_id, restaurant_id, menu_item_id, menu_item_name, category_id, category_name,
			quantity, unit_price, line_subtotal, line_total
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11
		)`

	_, err := r.execer.Exec(ctx, q,
		record.OrderID,
		record.OrganizationID,
		record.RestaurantID,
		record.MenuItemID,
		record.MenuItemName,
		record.CategoryID,
		record.CategoryName,
		record.Quantity,
		record.UnitPrice,
		record.LineSubtotal,
		record.LineTotal,
	)
	return err
}

func (r *PgxProjectionWriteRepository) InsertOrderExtraFact(ctx context.Context, record OrderExtraFactRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_order_extra_facts (
			order_id, organization_id, restaurant_id, menu_item_id, extra_id, extra_name, quantity, unit_price, total_price
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9
		)`

	_, err := r.execer.Exec(ctx, q,
		record.OrderID,
		record.OrganizationID,
		record.RestaurantID,
		record.MenuItemID,
		record.ExtraID,
		record.ExtraName,
		record.Quantity,
		record.UnitPrice,
		record.TotalPrice,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertRecentOrder(ctx context.Context, record RecentOrderRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_recent_orders (
			order_id, organization_id, restaurant_id, table_id, table_number, guest_count, status, total_amount, item_count, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (order_id) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    restaurant_id = EXCLUDED.restaurant_id,
		    table_id = EXCLUDED.table_id,
		    table_number = EXCLUDED.table_number,
		    guest_count = EXCLUDED.guest_count,
		    status = EXCLUDED.status,
		    total_amount = EXCLUDED.total_amount,
		    item_count = EXCLUDED.item_count,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.OrderID,
		record.OrganizationID,
		record.RestaurantID,
		nullIfEmpty(record.TableID),
		nullIfEmpty(record.TableNumber),
		record.GuestCount,
		record.Status,
		record.TotalAmount,
		record.ItemCount,
		record.CreatedAt,
	)
	return err
}

func (r *PgxProjectionWriteRepository) AppendRecentActivity(ctx context.Context, record RecentActivityRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_recent_activity (
			activity_type, organization_id, restaurant_id, entity_id, title, details, occurred_at
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)`

	_, err := r.execer.Exec(ctx, q,
		record.ActivityType,
		record.OrganizationID,
		record.RestaurantID,
		nullIfEmpty(record.EntityID),
		record.Title,
		record.DetailsJSON,
		record.OccurredAt,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertReplicaSyncState(ctx context.Context, record ReplicaSyncStateRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_replica_sync_state (
			sync_name, primary_high_watermark, replica_high_watermark, last_synced_at, status, details
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb)
		ON CONFLICT (sync_name) DO UPDATE
		SET primary_high_watermark = EXCLUDED.primary_high_watermark,
		    replica_high_watermark = EXCLUDED.replica_high_watermark,
		    last_synced_at = EXCLUDED.last_synced_at,
		    status = EXCLUDED.status,
		    details = EXCLUDED.details`

	_, err := r.execer.Exec(ctx, q,
		record.SyncName,
		record.PrimaryHighWatermark,
		record.ReplicaHighWatermark,
		record.LastSyncedAt,
		record.Status,
		record.DetailsJSON,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertDailyRollup(ctx context.Context, record DailyRollupWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_daily_rollup (
			id, restaurant_id, organization_id, date, restaurant_name, timezone, service_mode,
			total_revenue, orders_count, served_count, cancelled_count, average_order_value, peak_hour
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11, $12
		)
		ON CONFLICT (restaurant_id, date) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    restaurant_name = EXCLUDED.restaurant_name,
		    timezone = EXCLUDED.timezone,
		    service_mode = EXCLUDED.service_mode,
		    total_revenue = EXCLUDED.total_revenue,
		    orders_count = EXCLUDED.orders_count,
		    served_count = EXCLUDED.served_count,
		    cancelled_count = EXCLUDED.cancelled_count,
		    average_order_value = EXCLUDED.average_order_value,
		    peak_hour = EXCLUDED.peak_hour,
		    updated_at = NOW()`

	var peakHour any
	if record.PeakHour != nil {
		peakHour = *record.PeakHour
	}

	_, err := r.execer.Exec(ctx, q,
		record.RestaurantID,
		record.OrganizationID,
		record.Date,
		record.RestaurantName,
		record.Timezone,
		nullIfEmpty(record.ServiceMode),
		record.TotalRevenue,
		record.OrdersCount,
		record.ServedCount,
		record.CancelledCount,
		record.AverageOrderValue,
		peakHour,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertHourlyRollup(ctx context.Context, record HourlyRollupWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_hourly_rollup (
			id, restaurant_id, organization_id, date, hour, revenue, orders_count, active_orders_count, served_orders_count, cancelled_orders_count
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9
		)
		ON CONFLICT (restaurant_id, date, hour) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    revenue = EXCLUDED.revenue,
		    orders_count = EXCLUDED.orders_count,
		    active_orders_count = EXCLUDED.active_orders_count,
		    served_orders_count = EXCLUDED.served_orders_count,
		    cancelled_orders_count = EXCLUDED.cancelled_orders_count`

	_, err := r.execer.Exec(ctx, q,
		record.RestaurantID,
		record.OrganizationID,
		record.Date,
		record.Hour,
		record.Revenue,
		record.OrdersCount,
		record.ActiveOrdersCount,
		record.ServedOrdersCount,
		record.CancelledOrdersCount,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertItemStats(ctx context.Context, record ItemStatsWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_item_stats (
			id, restaurant_id, organization_id, menu_item_id, menu_item_name, category_id, category_name, date, ordered_count, revenue
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9
		)
		ON CONFLICT (restaurant_id, menu_item_id, date) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    menu_item_name = EXCLUDED.menu_item_name,
		    category_id = EXCLUDED.category_id,
		    category_name = EXCLUDED.category_name,
		    ordered_count = EXCLUDED.ordered_count,
		    revenue = EXCLUDED.revenue,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.RestaurantID,
		record.OrganizationID,
		record.MenuItemID,
		record.MenuItemName,
		record.CategoryID,
		record.CategoryName,
		record.Date,
		record.OrderedCount,
		record.Revenue,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertCategoryRollup(ctx context.Context, record CategoryRollupWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_category_rollup (
			id, organization_id, restaurant_id, category_id, category_name, date, ordered_count, revenue
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7
		)
		ON CONFLICT (restaurant_id, category_id, date) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    category_name = EXCLUDED.category_name,
		    ordered_count = EXCLUDED.ordered_count,
		    revenue = EXCLUDED.revenue,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.OrganizationID,
		record.RestaurantID,
		record.CategoryID,
		record.CategoryName,
		record.Date,
		record.OrderedCount,
		record.Revenue,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertExtraStats(ctx context.Context, record ExtraStatsWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_extra_stats (
			id, organization_id, restaurant_id, extra_id, extra_name, date, ordered_count, revenue
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7
		)
		ON CONFLICT (restaurant_id, extra_id, date) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    extra_name = EXCLUDED.extra_name,
		    ordered_count = EXCLUDED.ordered_count,
		    revenue = EXCLUDED.revenue,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.OrganizationID,
		record.RestaurantID,
		record.ExtraID,
		record.ExtraName,
		record.Date,
		record.OrderedCount,
		record.Revenue,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertStatusRollup(ctx context.Context, record StatusRollupWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_status_rollup (
			id, organization_id, restaurant_id, date, status, orders_count, revenue
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6
		)
		ON CONFLICT (restaurant_id, date, status) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    orders_count = EXCLUDED.orders_count,
		    revenue = EXCLUDED.revenue,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.OrganizationID,
		record.RestaurantID,
		record.Date,
		record.Status,
		record.OrdersCount,
		record.Revenue,
	)
	return err
}

func (r *PgxProjectionWriteRepository) UpsertFeedbackDailyRollup(ctx context.Context, record FeedbackDailyRollupWriteRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	const q = `
		INSERT INTO analytics_feedback_daily_rollup (
			id, organization_id, restaurant_id, date, feedback_count, rating_sum, average_rating, comments_count,
			rating_1_count, rating_2_count, rating_3_count, rating_4_count, rating_5_count
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12
		)
		ON CONFLICT (restaurant_id, date) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    feedback_count = EXCLUDED.feedback_count,
		    rating_sum = EXCLUDED.rating_sum,
		    average_rating = EXCLUDED.average_rating,
		    comments_count = EXCLUDED.comments_count,
		    rating_1_count = EXCLUDED.rating_1_count,
		    rating_2_count = EXCLUDED.rating_2_count,
		    rating_3_count = EXCLUDED.rating_3_count,
		    rating_4_count = EXCLUDED.rating_4_count,
		    rating_5_count = EXCLUDED.rating_5_count,
		    updated_at = NOW()`

	_, err := r.execer.Exec(ctx, q,
		record.OrganizationID,
		record.RestaurantID,
		record.Date,
		record.FeedbackCount,
		record.RatingSum,
		record.AverageRating,
		record.CommentsCount,
		record.Rating1Count,
		record.Rating2Count,
		record.Rating3Count,
		record.Rating4Count,
		record.Rating5Count,
	)
	return err
}

func (r *PgxProjectionWriteRepository) IncrementFeedbackDailyRollup(ctx context.Context, record FeedbackSubmissionRecord) error {
	if r == nil || r.execer == nil {
		return nil
	}

	rating1Count := 0
	rating2Count := 0
	rating3Count := 0
	rating4Count := 0
	rating5Count := 0

	switch record.Rating {
	case 1:
		rating1Count = 1
	case 2:
		rating2Count = 1
	case 3:
		rating3Count = 1
	case 4:
		rating4Count = 1
	case 5:
		rating5Count = 1
	}

	commentsCount := 0
	if record.CommentPresent {
		commentsCount = 1
	}

	const q = `
		INSERT INTO analytics_feedback_daily_rollup (
			id, organization_id, restaurant_id, date, feedback_count, rating_sum, average_rating, comments_count,
			rating_1_count, rating_2_count, rating_3_count, rating_4_count, rating_5_count
		) VALUES (
			gen_random_uuid(), $1, $2, $3, 1, $4, $5, $6,
			$7, $8, $9, $10, $11
		)
		ON CONFLICT (restaurant_id, date) DO UPDATE
		SET organization_id = EXCLUDED.organization_id,
		    feedback_count = analytics_feedback_daily_rollup.feedback_count + 1,
		    rating_sum = analytics_feedback_daily_rollup.rating_sum + EXCLUDED.rating_sum,
		    average_rating = (
		    	(analytics_feedback_daily_rollup.rating_sum + EXCLUDED.rating_sum)::numeric /
		    	NULLIF(analytics_feedback_daily_rollup.feedback_count + 1, 0)
		    ),
		    comments_count = analytics_feedback_daily_rollup.comments_count + EXCLUDED.comments_count,
		    rating_1_count = analytics_feedback_daily_rollup.rating_1_count + EXCLUDED.rating_1_count,
		    rating_2_count = analytics_feedback_daily_rollup.rating_2_count + EXCLUDED.rating_2_count,
		    rating_3_count = analytics_feedback_daily_rollup.rating_3_count + EXCLUDED.rating_3_count,
		    rating_4_count = analytics_feedback_daily_rollup.rating_4_count + EXCLUDED.rating_4_count,
		    rating_5_count = analytics_feedback_daily_rollup.rating_5_count + EXCLUDED.rating_5_count,
		    updated_at = NOW()`

	averageRating := 0.0
	if record.Rating > 0 {
		averageRating = float64(record.Rating)
	}

	_, err := r.execer.Exec(ctx, q,
		record.OrganizationID,
		record.RestaurantID,
		record.Date,
		record.Rating,
		averageRating,
		commentsCount,
		rating1Count,
		rating2Count,
		rating3Count,
		rating4Count,
		rating5Count,
	)
	return err
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}

	return value
}
