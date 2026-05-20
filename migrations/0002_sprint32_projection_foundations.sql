CREATE EXTENSION IF NOT EXISTS pgcrypto;

ALTER TABLE analytics_daily_rollup
    ALTER COLUMN restaurant_id TYPE TEXT USING restaurant_id::text;

ALTER TABLE analytics_hourly_rollup
    ALTER COLUMN restaurant_id TYPE TEXT USING restaurant_id::text;

ALTER TABLE analytics_item_stats
    ALTER COLUMN restaurant_id TYPE TEXT USING restaurant_id::text,
    ALTER COLUMN menu_item_id TYPE TEXT USING menu_item_id::text;

ALTER TABLE analytics_daily_rollup
    ADD COLUMN IF NOT EXISTS organization_id TEXT,
    ADD COLUMN IF NOT EXISTS restaurant_name TEXT,
    ADD COLUMN IF NOT EXISTS timezone TEXT,
    ADD COLUMN IF NOT EXISTS service_mode TEXT;

ALTER TABLE analytics_hourly_rollup
    ADD COLUMN IF NOT EXISTS organization_id TEXT,
    ADD COLUMN IF NOT EXISTS active_orders_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS served_orders_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cancelled_orders_count INTEGER NOT NULL DEFAULT 0;

ALTER TABLE analytics_item_stats
    ADD COLUMN IF NOT EXISTS organization_id TEXT,
    ADD COLUMN IF NOT EXISTS menu_item_name TEXT,
    ADD COLUMN IF NOT EXISTS category_id TEXT,
    ADD COLUMN IF NOT EXISTS category_name TEXT;

CREATE TABLE IF NOT EXISTS analytics_events_processed (
    event_id TEXT PRIMARY KEY,
    event_type TEXT NOT NULL,
    source TEXT NOT NULL,
    organization_id TEXT,
    restaurant_id TEXT,
    trace_id TEXT,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_events_processed_processed_at_idx
    ON analytics_events_processed (processed_at DESC);

CREATE TABLE IF NOT EXISTS analytics_restaurants (
    restaurant_id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL,
    service_mode TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_event_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_restaurants_org_idx
    ON analytics_restaurants (organization_id, is_active, name);

CREATE TABLE IF NOT EXISTS analytics_menu_items (
    menu_item_id TEXT PRIMARY KEY,
    restaurant_id TEXT NOT NULL,
    category_id TEXT NOT NULL,
    category_name TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    price NUMERIC(12,2) NOT NULL DEFAULT 0,
    image_url TEXT,
    extra_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_menu_items_restaurant_category_idx
    ON analytics_menu_items (restaurant_id, category_id, is_active);

CREATE TABLE IF NOT EXISTS analytics_extras (
    extra_id TEXT PRIMARY KEY,
    restaurant_id TEXT NOT NULL,
    name TEXT NOT NULL,
    price NUMERIC(12,2) NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS analytics_extras_restaurant_idx
    ON analytics_extras (restaurant_id, is_active, name);

CREATE TABLE IF NOT EXISTS analytics_staff_members (
    staff_assignment_id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    full_name TEXT NOT NULL,
    role TEXT NOT NULL,
    employment_status TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_staff_members_restaurant_idx
    ON analytics_staff_members (restaurant_id, is_active, role);

CREATE INDEX IF NOT EXISTS analytics_staff_members_org_idx
    ON analytics_staff_members (organization_id, is_active);

CREATE TABLE IF NOT EXISTS analytics_recent_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id TEXT NOT NULL UNIQUE,
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    table_id TEXT,
    table_number TEXT,
    guest_count INTEGER,
    status TEXT NOT NULL,
    total_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
    item_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_recent_orders_restaurant_created_idx
    ON analytics_recent_orders (restaurant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS analytics_recent_activity (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    activity_type TEXT NOT NULL,
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    entity_id TEXT,
    title TEXT NOT NULL,
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_recent_activity_restaurant_occurred_idx
    ON analytics_recent_activity (restaurant_id, occurred_at DESC);

CREATE TABLE IF NOT EXISTS analytics_order_facts (
    order_id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    service_date DATE NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    served_at TIMESTAMPTZ,
    service_mode TEXT,
    table_id TEXT,
    table_number TEXT,
    guest_count INTEGER,
    subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
    total_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
    status TEXT NOT NULL,
    payment_status TEXT,
    source_event_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_order_facts_restaurant_service_date_idx
    ON analytics_order_facts (restaurant_id, service_date DESC, occurred_at DESC);

CREATE INDEX IF NOT EXISTS analytics_order_facts_org_service_date_idx
    ON analytics_order_facts (organization_id, service_date DESC, occurred_at DESC);

CREATE TABLE IF NOT EXISTS analytics_order_item_facts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id TEXT NOT NULL REFERENCES analytics_order_facts(order_id) ON DELETE CASCADE,
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    menu_item_id TEXT NOT NULL,
    menu_item_name TEXT NOT NULL,
    category_id TEXT NOT NULL,
    category_name TEXT NOT NULL,
    quantity INTEGER NOT NULL DEFAULT 1,
    unit_price NUMERIC(12,2) NOT NULL DEFAULT 0,
    line_subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
    line_total NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_order_item_facts_order_idx
    ON analytics_order_item_facts (order_id);

CREATE INDEX IF NOT EXISTS analytics_order_item_facts_restaurant_category_idx
    ON analytics_order_item_facts (restaurant_id, category_id, created_at DESC);

CREATE TABLE IF NOT EXISTS analytics_order_extra_facts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id TEXT NOT NULL REFERENCES analytics_order_facts(order_id) ON DELETE CASCADE,
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    menu_item_id TEXT NOT NULL,
    extra_id TEXT NOT NULL,
    extra_name TEXT NOT NULL,
    quantity INTEGER NOT NULL DEFAULT 1,
    unit_price NUMERIC(12,2) NOT NULL DEFAULT 0,
    total_price NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS analytics_order_extra_facts_order_idx
    ON analytics_order_extra_facts (order_id);

CREATE INDEX IF NOT EXISTS analytics_order_extra_facts_restaurant_extra_idx
    ON analytics_order_extra_facts (restaurant_id, extra_id, created_at DESC);

CREATE TABLE IF NOT EXISTS analytics_category_rollup (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    category_id TEXT NOT NULL,
    category_name TEXT NOT NULL,
    date DATE NOT NULL,
    ordered_count INTEGER NOT NULL DEFAULT 0,
    revenue NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_category_rollup_restaurant_category_date_unique UNIQUE (restaurant_id, category_id, date)
);

CREATE INDEX IF NOT EXISTS analytics_category_rollup_date_idx
    ON analytics_category_rollup (date DESC, restaurant_id, category_id);

CREATE TABLE IF NOT EXISTS analytics_extra_stats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    extra_id TEXT NOT NULL,
    extra_name TEXT NOT NULL,
    date DATE NOT NULL,
    ordered_count INTEGER NOT NULL DEFAULT 0,
    revenue NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_extra_stats_restaurant_extra_date_unique UNIQUE (restaurant_id, extra_id, date)
);

CREATE INDEX IF NOT EXISTS analytics_extra_stats_date_idx
    ON analytics_extra_stats (date DESC, restaurant_id, extra_id);

CREATE TABLE IF NOT EXISTS analytics_status_rollup (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    date DATE NOT NULL,
    status TEXT NOT NULL,
    orders_count INTEGER NOT NULL DEFAULT 0,
    revenue NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_status_rollup_restaurant_date_status_unique UNIQUE (restaurant_id, date, status)
);

CREATE INDEX IF NOT EXISTS analytics_status_rollup_date_idx
    ON analytics_status_rollup (date DESC, restaurant_id, status);

CREATE TABLE IF NOT EXISTS analytics_feedback_daily_rollup (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id TEXT NOT NULL,
    restaurant_id TEXT NOT NULL,
    date DATE NOT NULL,
    feedback_count INTEGER NOT NULL DEFAULT 0,
    rating_sum INTEGER NOT NULL DEFAULT 0,
    average_rating NUMERIC(4,2) NOT NULL DEFAULT 0,
    comments_count INTEGER NOT NULL DEFAULT 0,
    rating_1_count INTEGER NOT NULL DEFAULT 0,
    rating_2_count INTEGER NOT NULL DEFAULT 0,
    rating_3_count INTEGER NOT NULL DEFAULT 0,
    rating_4_count INTEGER NOT NULL DEFAULT 0,
    rating_5_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_feedback_daily_rollup_restaurant_date_unique UNIQUE (restaurant_id, date)
);

CREATE INDEX IF NOT EXISTS analytics_feedback_daily_rollup_date_idx
    ON analytics_feedback_daily_rollup (date DESC, restaurant_id);

CREATE TABLE IF NOT EXISTS analytics_replica_sync_state (
    sync_name TEXT PRIMARY KEY,
    primary_high_watermark TIMESTAMPTZ,
    replica_high_watermark TIMESTAMPTZ,
    last_synced_at TIMESTAMPTZ,
    status TEXT NOT NULL,
    details JSONB NOT NULL DEFAULT '{}'::jsonb
);
