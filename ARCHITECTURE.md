# analytics-service Architecture

Version: 1.1-hardened
Date: 2026-05-31
Language: Go
Framework: Gin

## 1. Responsibility

analytics-service owns Cauppo reporting projections:

- RabbitMQ event ingestion and idempotency.
- Restaurant, staff, menu item, extra, order, order item, order extra, feedback, recent order, and recent activity projections.
- Manager live counters and dashboard snapshots.
- Hourly/daily/item/category/extra/status/feedback rollups.
- Read-replica sync state and freshness metadata.
- Manager overview and analytics REST APIs.
- Manager live analytics WebSocket.
- Owner organization analytics REST APIs and restaurant drill-down.

It does not own source-of-truth orders, menus, feedback, restaurants, users, subscriptions, or operational notification delivery.

## 2. Runtime Dependencies

| Dependency | Purpose |
|---|---|
| PostgreSQL `cauppo_analytics` | Primary projections, facts, rollups, sync state |
| PostgreSQL `cauppo_analytics_read` | Read-replica/analytics read store |
| Redis | Live manager counters and WebSocket support |
| RabbitMQ | Domain event ingestion |
| user-service | Active-role introspection, restaurant/staff projection repair |
| menu-service | Catalog projection repair |

Internal port: `8083`.

## 3. Public API

| Method | Path | Auth | Role | Purpose |
|---|---|---|---|---|
| GET | `/health` | No | - | Dependency health |
| GET | `/ready` | No | - | Dependency and consumer readiness |
| GET | `/v1/manager/analytics/overview` | Bearer + active-role ref | MANAGER | Today manager overview: KPIs, intraday buckets, recent orders, popular items |
| GET | `/v1/manager/analytics/stats` | Bearer + active-role ref | MANAGER | Historical manager analytics for `today`, `week`, `month`, `year`, or custom range |
| WS | `/v1/manager/analytics/live` | WebSocket carrier | MANAGER | Manager live analytics stream |
| GET | `/v1/owner/analytics/overview` | Bearer + active-role ref | OWNER | Organization overview across restaurants |
| GET | `/v1/owner/analytics/stats` | Bearer + active-role ref | OWNER | Organization analytics charts |
| GET | `/v1/owner/analytics/by-restaurant` | Bearer + active-role ref | OWNER | Restaurant comparison alias |
| GET | `/v1/owner/restaurants/:restaurantId/analytics` | Bearer + active-role ref | OWNER | Owner-scoped restaurant analytics drill-down |
| GET | `/v1/owner/analytics/feedback/global` | Bearer + active-role ref | OWNER | Organization feedback analytics |

Stats period query contract:

- `period=today|week|month|year|custom`
- `from=YYYY-MM-DD` and `to=YYYY-MM-DD` for custom ranges

Owner analytics is REST-only in the current implementation.

## 4. Database

Migrations live in `migrations/`.

| Table | Purpose |
|---|---|
| `analytics_events_processed` | Idempotency ledger for consumed events |
| `analytics_restaurants` | Restaurant projection |
| `analytics_menu_items` | Menu item projection and extra IDs |
| `analytics_extras` | Extra projection |
| `analytics_staff_members` | Staff projection |
| `analytics_order_facts` | Immutable order facts |
| `analytics_order_item_facts` | Order item facts |
| `analytics_order_extra_facts` | Order extra facts |
| `analytics_daily_rollup` | Daily restaurant/org rollup |
| `analytics_hourly_rollup` | Hourly revenue/order/status buckets |
| `analytics_item_stats` | Item-level daily stats |
| `analytics_category_rollup` | Category daily stats |
| `analytics_extra_stats` | Extra/add-on daily stats |
| `analytics_status_rollup` | Status-level daily stats |
| `analytics_feedback_daily_rollup` | Feedback count/rating rollups |
| `analytics_recent_orders` | Manager overview recent order rows |
| `analytics_recent_activity` | Owner recent activity rows |
| `analytics_replica_sync_state` | Read-replica freshness state |

Most analytics tables intentionally store denormalized restaurant, organization, catalog, staff, and status identifiers instead of enforcing foreign keys to projection rows. The physical foreign keys are limited to `analytics_order_item_facts.order_id` and `analytics_order_extra_facts.order_id` referencing `analytics_order_facts.order_id`; rollups and projections are event-derived read models and can be rebuilt from the primary facts/events.

Database ownership and invariants:

- Projection tables such as restaurants, staff, menu items, and extras are local read models, not source-of-truth masters.
- Rollup tables are optimized for manager and owner reads; they keep denormalized `restaurant_id`, `organization_id`, labels, dates, and dimensions so dashboards do not join across service databases.
- PostgreSQL checks bound hours, ratings, status values, counts, and monetary values. Negative revenue/count rollups are invalid.
- Owner queries are supported by organization/date/restaurant indexes; manager queries are supported by restaurant/date/hour/item indexes.
- `analytics_replica_sync_state` records primary-to-read-store freshness so APIs can expose `fresh`, `stale`, or `unavailable` data rather than hiding replica lag.

## 5. Events Consumed

| Exchange | Routing keys | Projection effect |
|---|---|---|
| `cauppo.orders` | `order.created`, `order.status_changed`, `order.cancelled`, `order.paid`, `promo.redeemed` | Order facts, counters, recent orders, rollups, promo impact |
| `cauppo.table_sessions` | table-session lifecycle events | Operational dimensions where present |
| `cauppo.restaurants` | restaurant lifecycle and mode change events | Restaurant projection and service-mode dimensions |
| `cauppo.users` | staff lifecycle events | Staff projection |
| `cauppo.menu` | menu item/category/extra events | Catalog projection and item/category/extra attribution |
| `cauppo.feedback` | `feedback.submitted` | Feedback rollups and owner/manager feedback metrics |

The event consumer records processed event IDs before applying idempotent projection changes.

## 6. Read Model Behavior

Manager overview:

- Uses Redis live counters/snapshots when available.
- Falls back to PostgreSQL rollups/projections when Redis buckets are missing.
- Returns freshness metadata indicating `fresh`, `stale`, or `unavailable` and `redis`, `rollup`, or `replica` source.
- Includes today revenue, orders, average order value, active/served/paid/cancelled counters, recent orders, popular items, and intraday revenue buckets.

Manager analytics:

- Reads period-based historical charts from projections/rollups.
- Provides revenue trend, peak hours/days, popular/top revenue items, category revenue, extras/add-ons revenue, and KPIs.

Owner analytics:

- Aggregates restaurants by organization context from active-role introspection.
- Provides organization KPIs, restaurant comparison, restaurant drill-down, recent activity, and global feedback analytics.
- Does not expose an owner live WebSocket.

## 7. WebSocket

| Path | Roles | Purpose |
|---|---|---|
| `/v1/manager/analytics/live` | MANAGER | Live manager analytics updates/status |

Transport auth uses the browser-compatible WebSocket protocol carrier containing Zitadel bearer proof plus active-role session reference. The introspected role must be `MANAGER` with restaurant context.

## 8. Key Rules

- Analytics data is derived; source services remain authoritative.
- Owner scoping is organization-based.
- Manager scoping is restaurant-based.
- Event participant metadata is analytical context only, never authorization authority.
- Freshness is part of the contract, not a UI-only concern.
- Read-replica lag is represented through `analytics_replica_sync_state`.

## 9. Verification

Run from `analytics-service/`:

```bash
go vet ./...
go test ./...
```
