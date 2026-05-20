# Sprint 32 Analytics Schema Plan

**Date:** 2026-05-17
**Status:** Frozen for implementation

## Goal

Extend analytics-service storage so every Sprint 32 chart and owner support metric has a durable home in analytics primary and a deterministic path to analytics read-replica reads.

## Migration Sequence

### Phase 1: Projection Foundations

Create:

- `analytics_events_processed`
- `analytics_restaurants`
- `analytics_menu_items`
- `analytics_extras`
- `analytics_staff_members`
- `analytics_recent_orders`
- `analytics_recent_activity`

Purpose:

- idempotent event processing
- restaurant timezone and ownership projection
- item, category, and extra naming snapshots for read models
- staff roster projection for owner active staff counts
- bounded recent-order and recent-activity read models

### Phase 2: Immutable Fact Tables

Create:

- `analytics_order_facts`
- `analytics_order_item_facts`
- `analytics_order_extra_facts`

Required columns:

- tenant scope: `organization_id`, `restaurant_id`
- order identity: `order_id`
- service date/time: `service_date`, `occurred_at`, `paid_at`, `cancelled_at`, `served_at`
- operational dimensions: `service_mode`, `table_id`, `table_number`, `guest_count`
- commercial totals: `subtotal`, `discount_amount`, `total_amount`
- immutable snapshots for item, category, and extra names

Purpose:

- canonical revenue attribution
- category and extra analytics
- replay-safe rollup rebuilding

### Phase 3: Rollups

Create or extend:

- `analytics_daily_rollup`
- `analytics_hourly_rollup`
- `analytics_item_stats`
- `analytics_category_rollup`
- `analytics_extra_stats`
- `analytics_feedback_daily_rollup`

Required support:

- manager overview KPIs and deltas
- manager analytics trend, peak hours, peak days, top items, top revenue items
- owner comparison tables and multi-restaurant revenue trend
- owner average rating and feedback distributions

### Phase 4: Replica Freshness

Create:

- `analytics_replica_sync_state`

Required columns:

- `sync_name`
- `primary_high_watermark`
- `replica_high_watermark`
- `last_synced_at`
- `status`

Purpose:

- prove local read-replica freshness during isolated-test certification

## Read/Write Strategy

- Redis remains the low-latency manager live cache.
- Analytics primary receives projection writes and rollup updates.
- Analytics read-replica serves owner analytics and manager historical stats once synced.
- Local compose may use a deterministic copy worker instead of physical PostgreSQL streaming replication, but freshness must be explicit and testable.
