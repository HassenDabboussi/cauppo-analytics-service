CREATE TABLE IF NOT EXISTS analytics_daily_rollup (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL,
    date DATE NOT NULL,
    total_revenue NUMERIC(12,2) NOT NULL DEFAULT 0,
    orders_count INTEGER NOT NULL DEFAULT 0,
    served_count INTEGER NOT NULL DEFAULT 0,
    cancelled_count INTEGER NOT NULL DEFAULT 0,
    average_order_value NUMERIC(10,2) NOT NULL DEFAULT 0,
    peak_hour SMALLINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_daily_rollup_peak_hour_range CHECK (peak_hour IS NULL OR (peak_hour >= 0 AND peak_hour <= 23)),
    CONSTRAINT analytics_daily_rollup_restaurant_date_unique UNIQUE (restaurant_id, date)
);

CREATE INDEX IF NOT EXISTS analytics_daily_rollup_date_idx
    ON analytics_daily_rollup (date DESC, restaurant_id);

CREATE TABLE IF NOT EXISTS analytics_hourly_rollup (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL,
    date DATE NOT NULL,
    hour SMALLINT NOT NULL,
    revenue NUMERIC(12,2) NOT NULL DEFAULT 0,
    orders_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_hourly_rollup_hour_range CHECK (hour >= 0 AND hour <= 23),
    CONSTRAINT analytics_hourly_rollup_restaurant_date_hour_unique UNIQUE (restaurant_id, date, hour)
);

CREATE INDEX IF NOT EXISTS analytics_hourly_rollup_date_idx
    ON analytics_hourly_rollup (date DESC, restaurant_id, hour);

CREATE TABLE IF NOT EXISTS analytics_item_stats (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL,
    menu_item_id UUID NOT NULL,
    date DATE NOT NULL,
    ordered_count INTEGER NOT NULL DEFAULT 0,
    revenue NUMERIC(12,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT analytics_item_stats_restaurant_item_date_unique UNIQUE (restaurant_id, menu_item_id, date)
);

CREATE INDEX IF NOT EXISTS analytics_item_stats_date_idx
    ON analytics_item_stats (date DESC, restaurant_id, menu_item_id);