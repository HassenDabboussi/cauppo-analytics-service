# Analytics Service Architecture
Version: 0.1.0
Language: Go
Framework: Gin 1.12.0

## 1. Service Overview

- Responsibility in the system:
  - Maintains real-time operational KPIs and historical rollups for manager and owner analytics.
  - Bridges RabbitMQ event streams into Redis live counters and analytical Postgres projections.
- What it owns:
  - Databases `cauppo_analytics` and read path `cauppo_analytics_read`
  - Daily/hourly/item rollups
  - Manager realtime analytics stream at `/v1/manager/analytics/live`
- What it does NOT own:
  - Order, menu, feedback, user, or notification authority
  - Owner realtime websocket delivery; owners are REST-only in v0.1

## 2. Tech Stack

- Language/runtime:
  - Go 1.26
- Framework:
  - Gin 1.12.0
- Key dependencies:
  - PostgreSQL 18.3 primary + analytics read replica
  - Redis 8.6.1 for live counters and hot dashboard snapshots
  - RabbitMQ 4.2.5 for event consumption and rollup-complete publication
  - WebSocket support through Gin-compatible upgrader stack
  - Internal HTTP client for `user-service` restaurant-to-organization resolution
- Test runner and libraries:
  - `go test`
  - `httptest` integration tests
  - JSON Schema fixture validation for consumed/emitted events
  - k6 for counter-update throughput and websocket fan-out performance

## 3. Directory Structure

```text
.
├── cmd/api/
├── internal/
│   ├── config/                 # Env/config parsing
│   ├── http/
│   │   ├── handlers/           # Manager/owner REST + websocket handlers
│   │   ├── middleware/         # Auth, trace, error mapping
│   │   └── presenters/         # Response formatting
│   ├── domain/
│   │   ├── live/               # Redis counter updates and manager live snapshots
│   │   ├── rollups/            # Daily/hourly aggregation jobs
│   │   ├── reports/            # Historical query services
│   │   └── ownership/          # Owner cross-restaurant aggregation
│   ├── persistence/            # Primary/read-replica repositories
│   ├── cache/                  # Redis key management
│   ├── integrations/
│   │   └── userservice/        # Batch resolve org/restaurant mappings
│   ├── events/                 # RabbitMQ consumers/publishers
│   ├── websocket/              # Manager live analytics stream
│   └── lib/
├── contracts/
│   ├── events/
│   └── ws/
├── migrations/
├── tests/
│   ├── integration/
│   ├── contract/
│   ├── benchmarks/
│   └── fixtures/
├── Dockerfile
├── go.mod
├── go.sum
└── ARCHITECTURE.md
```

## 4. API Catalog

| Method | Path | Auth Required | Description | Request summary | Success summary |
|---|---|---|---|---|---|
| GET | `/v1/manager/analytics/overview` | MANAGER | Realtime today overview | Header JWT | Today KPIs, recent orders, popular items |
| GET | `/v1/manager/analytics/stats` | MANAGER | Historical restaurant analytics | `period` or custom date range | Summary + revenue/status/hour/category/item breakdowns |
| WS | `/v1/manager/analytics/live` | MANAGER | Realtime manager dashboard stream | JWT at connect | Live updates, popular-item deltas, status-change messages |
| GET | `/v1/owner/analytics/overview` | OWNER | Cross-restaurant overview | Header JWT | Aggregated organization KPIs + by-restaurant slice |
| GET | `/v1/owner/analytics/stats` | OWNER | Cross-restaurant period analytics | `period`, date range, optional `restaurantId` | Aggregated stats + trend/comparison data |
| GET | `/v1/owner/analytics/feedback/global` | OWNER | Aggregated feedback metrics | Header JWT | Rating distribution + restaurant ranking summary |

Canonical note:
- Owner analytics remain REST-only; no owner websocket endpoint is allowed in v0.1.

## 5. Data Models

Databases: `cauppo_analytics` (write primary), `cauppo_analytics_read` (heavy read path)

### Physical tables owned by this service

#### `analytics_daily_rollup`

| Column | Type | Constraints |
|---|---|---|
| `id` | UUID | PK |
| `restaurant_id` | UUID | logical ref to restaurant authority, not null |
| `date` | date | not null |
| `total_revenue` | decimal(12,2) | default 0 |
| `orders_count` | integer | default 0 |
| `served_count` | integer | default 0 |
| `cancelled_count` | integer | default 0 |
| `average_order_value` | decimal(10,2) | default 0 |
| `peak_hour` | smallint | check 0-23 |
| `created_at` | timestamptz | default now() |
| `updated_at` | timestamptz | default now() |

Unique key:
- `(restaurant_id, date)`

#### `analytics_hourly_rollup`

| Column | Type | Constraints |
|---|---|---|
| `id` | UUID | PK |
| `restaurant_id` | UUID | logical ref to restaurant authority, not null |
| `date` | date | not null |
| `hour` | smallint | not null, check 0-23 |
| `revenue` | decimal(12,2) | default 0 |
| `orders_count` | integer | default 0 |
| `created_at` | timestamptz | default now() |

Unique key:
- `(restaurant_id, date, hour)`

#### `analytics_item_stats`

| Column | Type | Constraints |
|---|---|---|
| `id` | UUID | PK |
| `restaurant_id` | UUID | logical ref to restaurant authority, not null |
| `menu_item_id` | UUID | logical ref to menu-service item, not null |
| `date` | date | not null |
| `ordered_count` | integer | default 0 |
| `revenue` | decimal(12,2) | default 0 |
| `created_at` | timestamptz | default now() |
| `updated_at` | timestamptz | default now() |

Unique key:
- `(restaurant_id, menu_item_id, date)`

### Redis live-counter model

| Key pattern | Description |
|---|---|
| `analytics:{restaurantId}:{date}:revenue` | Today revenue counter |
| `analytics:{restaurantId}:{date}:orders` | Today orders count |
| `analytics:{restaurantId}:{date}:served` | Today served count |
| `analytics:{restaurantId}:{date}:cancelled` | Today cancelled count |
| `analytics:{restaurantId}:{date}:active` | Current active orders |
| `analytics:{restaurantId}:{date}:items:{itemId}` | Per-item counter hash |
| `analytics:{restaurantId}:{date}:hourly:{hour}` | Hour bucket counter hash |

Cross-service rule:
- All restaurant and menu-item references are logical UUID references. The service never runs cross-database joins.

## 6. Events

### Published

| Topic / Routing Key | Payload shape |
|---|---|
| `cauppo.analytics` / `analytics.daily_rollup_completed` | `{ restaurantId, date, totalRevenue, ordersCount, servedCount, cancelledCount, averageOrderValue, peakHour }` |

### Subscribed

| Topic / Routing Key | Purpose |
|---|---|
| `cauppo.orders` / `order.created` | Increment live counters and item stats |
| `cauppo.orders` / `order.status_changed` | Update active/served counters and push manager live updates |
| `cauppo.orders` / `order.cancelled` | Decrement active counts and increment cancelled counts |
| `cauppo.feedback` / `feedback.submitted` | Maintain feedback metrics for manager/owner views |
| `cauppo.menu` / `menu_item.created` | Initialize item analytics rows |
| `cauppo.menu` / `menu_item.deleted` | Archive item analytics lineage |
| `cauppo.menu` / `category.deleted` | Repair orphaned category aggregates |
| `cauppo.menu` / `extra.deleted` | Keep attribution views consistent |
| `cauppo.orders` / `promo.redeemed` | Track promotion usage and discount impact |
| `cauppo.subscriptions` / `subscription.created` | Feed owner/business KPIs |
| `cauppo.subscriptions` / `subscription.renewed` | Feed owner/business KPIs |
| `cauppo.payments` / `payment.succeeded` | Feed owner/business KPIs |

## 7. External Integrations

| Integration | Usage | Auth pattern |
|---|---|---|
| Redis | Live counters and hot dashboard snapshots | Private network URL |
| RabbitMQ | Consume operational events and publish rollup completion | Private broker credentials |
| `user-service` internal REST | Resolve restaurant-to-organization mappings for owner aggregation | Private network only |
| Zitadel | Validate MANAGER and OWNER JWTs | Cached JWKS validation |

## 8. Coding Standards

- Naming conventions:
  - Packages: lower-case nouns
  - Exported symbols: PascalCase
  - Internal vars/functions: camelCase
- Error handling:
  - REST failures use the shared system error contract.
  - WebSocket messages use typed message envelopes and explicit `type` fields.
- Logging:
  - Structured JSON with `traceId`, `restaurantId`, `organizationId`, `eventType`, and `rollupDate` where applicable.
- File organization rules:
  - Event handlers update live counters first, then projection tables, then websocket snapshots.
  - Read-replica query code stays separate from primary-write repositories.

## 9. Testing Strategy

- Runner/configuration:
  - `go test ./...`
  - Integration tests for live-counter updates and historical report queries
  - Contract tests for consumed events and websocket message schemas
  - k6 for order-event throughput and live websocket fan-out
- Test locations:
  - `tests/integration/` for event-to-counter and report flows
  - `tests/contract/` for event schemas and websocket contracts
  - `tests/benchmarks/` for high-volume aggregation paths
- Task Mode classification guide:
  - `NO-TEST`: Dockerfile changes, read-replica wiring, migration scaffolding
  - `IMPLEMENT-FIRST`: No backend equivalent
  - `BDD-TDD`: rollup generation, peak-hour calculation, trend comparison logic, counter decrement rules
  - `CONTRACT-TDD`: manager/owner analytics endpoints and manager live websocket payloads
  - `CONTRACT-CDC`: all consumed event schemas and the emitted daily-rollup event
- Performance/load approach:
  - Validate manager overview under <50ms target on hot path
  - Validate owner queries off the read replica and ensure live dashboards do not depend on replica freshness

## 10. Infrastructure Requirements

- Database setup:
  - Primary database: `cauppo_analytics`
  - Read path: `cauppo_analytics_read`
  - Service-scoped migrations apply only to the primary
- Environment variables:
  - `PORT=8083`
  - `CAUPPO_ENV`
  - `CAUPPO_TRACE_HEADER`
  - `DATABASE_URL`
  - `ANALYTICS_READ_REPLICA_URL`
  - `REDIS_URL`
  - `RABBITMQ_URL`
  - `ZITADEL_ISSUER_URL`
  - `ZITADEL_AUDIENCE`
  - `USER_SERVICE_INTERNAL_URL`
  - `ANALYTICS_LIVE_TTL_HOURS`
- Environment contract:
  - Supported runtime environments: `development`, `test`, `staging`, `production`.
  - `CAUPPO_ENV` must be validated at startup against `development`, `test`, `staging`, and `production`; the process must exit on any other value.
  - The repository-local `.env.example` is the canonical onboarding contract for the unprefixed runtime variables above. No parent-workspace or sibling-repository env file is part of this service contract.
- Required Docker configuration:
  - Multi-stage Go build to a minimal non-root runtime image
  - Healthcheck against `/health`
  - Private network access to Postgres, Redis, RabbitMQ, and `user-service`
- Health check endpoint specification:
  - `GET /health`
  - Checks primary Postgres, read replica reachability, Redis, and RabbitMQ
- Port assignment:
  - Internal bind port `8083`

## 11. Service-Specific Notes

- Manager dashboards are realtime; owner analytics are intentionally delayed and REST-only.
- Live counters are authoritative for “today” views; historical reports come from rollups/read replica.
- Any future owner realtime feature requires a system-architecture change, not a local service-only change.