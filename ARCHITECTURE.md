# Analytics Service ARCHITECTURE.md
Version: 0.1.5
Date: 2026-05-12
Language: Go
Framework: Gin 1.12.0

## 1. Service Responsibility
analytics-service owns manager KPIs, historical restaurant and organization rollup reads, owner aggregate analytics, and the manager-only live analytics stream. It does not own order, menu, feedback, payment, table-session, or user authority, and it does not provide owner realtime sockets in v0.1. Its current runtime is a read-path service backed by Redis and PostgreSQL; event ingestion and rollup worker responsibilities are intended service responsibilities but are not started from the production boot path yet.

### Runtime Status (2026-05-12)
- All five documented analytics REST endpoints are mounted from the production router and wired to repository implementations: `GET /v1/manager/analytics/overview`, `GET /v1/manager/analytics/stats`, `GET /v1/owner/analytics/overview`, `GET /v1/owner/analytics/stats`, and `GET /v1/owner/analytics/feedback/global`.
- Manager overview: Redis-backed live counters (`RedisManagerLiveRepository`) with fallback to PostgreSQL daily rollup (`PgxManagerRollupRepository`) when Redis misses.
- Manager stats: PostgreSQL period aggregates via `PgxManagerStatsRepository`, reporting actual replica sync timestamp in freshness metadata.
- Owner overview: PostgreSQL org-scoped aggregation across restaurants via `PgxOwnerAggregateRepository`, scoped by the active-role introspection result for the OWNER organization context; raw JWT claims remain identity inputs, not the final authorization authority.
- Owner stats: organization-level aggregate stats are derived from `PgxOwnerAggregateRepository`; optional `restaurantId` query narrows the response shape to a restaurant-level owner-visible stats view when the repository snapshot contains that restaurant.
- The four overview and stats endpoints append a canonical `freshness` object — see §4.1.
- `cmd/server/main.go` connects PostgreSQL primary/read-replica, Redis, and RabbitMQ for readiness and future consumers, but it does not start RabbitMQ event consumers, Redis counter mutators, or rollup persistence workers yet.
- The manager live WebSocket route is part of the live `active-role-only` runtime. The handshake uses the shared browser-compatible WebSocket carrier, admits `MANAGER` only, and requires bearer verification plus user-service active-role introspection before subscription begins.
- Protected analytics routes intentionally trust only Zitadel-verifiable bearer tokens for the configured shared API project audience value minted by Zitadel when the client requests `urn:zitadel:iam:org:project:id:{projectId}:aud`. A locally signed user-service scoped token, a token minted for a service-local audience such as `user-service`, a token carrying only the logical alias `cauppo-api` when runtime is configured differently, or a protected request missing valid active-role context is non-canonical for analytics-service and must be rejected.
- Legacy `dual`, selected-role-in-bearer, bearer-claim role/context authority, query-token WebSocket auth, first-message WebSocket auth, proof-only gates, and recovery-manifest contract gates are historical migration/proof artifacts. They are not active runtime behavior and must not be reintroduced into normal contract verification.

## 2. Technology Stack
| Component | Library/Version | Purpose |
|---|---|---|
| Language | Go 1.26 | Service implementation language |
| Framework | Gin 1.12.0 | HTTP routing and middleware composition |
| Database Driver | github.com/jackc/pgx/v5 5.7.0 | PostgreSQL access |
| Cache | github.com/redis/go-redis/v9 9.7.0 | Live counters and hot dashboard snapshots |
| Messaging | github.com/rabbitmq/amqp091-go 1.10.0 | RabbitMQ event consumption and publication |
| Database | PostgreSQL 18.3 | Primary analytics store plus read replica |
| Broker | RabbitMQ 4.2.5 | Cross-service async event bus |
| Testing | go test | Integration, contract, and benchmark test runner |
| Containerization | Docker | Multi-stage build and runtime packaging |

## 3. Directory Structure
```text
analytics-service/
├── cmd/
│   ├── api/
│   └── server/
├── internal/
│   ├── analytics/
│   ├── config/
│   ├── db/
│   ├── handler/
│   ├── http/
│   ├── integrations/
│   ├── middleware/
│   ├── router/
│   └── websocket/
├── migrations/
├── tests/
│   ├── benchmarks/
│   ├── contract/
│   ├── fixtures/
│   └── integration/
├── ARCHITECTURE.md
├── Dockerfile
├── go.mod
├── go.sum
└── Makefile
```

## 4. API Catalog
| Method | Path | Auth | Role(s) | Summary |
|---|---|---|---|---|
| GET | /health | No | — | Liveness and dependency health check |
| GET | /v1/manager/analytics/overview | Yes | MANAGER | Read today’s realtime overview for the selected restaurant |
| GET | /v1/manager/analytics/stats | Yes | MANAGER | Read historical restaurant analytics |
| WS | /v1/manager/analytics/live | Yes | MANAGER | Subscribe to manager realtime analytics updates |
| GET | /v1/owner/analytics/overview | Yes | OWNER | Read aggregated organization overview |
| GET | /v1/owner/analytics/stats | Yes | OWNER | Read aggregated organization statistics |
| GET | /v1/owner/analytics/feedback/global | Yes | OWNER | Read aggregated feedback metrics across the organization |

### Internal Endpoints
No canonical internal REST endpoints are exposed by analytics-service in v0.1.

### Authorization Claim Contract
- Protected analytics REST routes and the manager live WebSocket are `active-role-only` surfaces. The service first verifies the Zitadel bearer locally against the configured issuer, JWKS, and shared API audience, then resolves the selected business context through `POST /internal/v1/auth/active-role/introspect` on user-service using `X-Cauppo-Active-Role`.
- Manager routes require an introspection result with `role=MANAGER`, `contextType=restaurant`, and a canonical restaurant context identifier. The resolved restaurant context is the only authority for request scoping.
- Owner routes require an introspection result with `role=OWNER`, `contextType=organization`, and a canonical organization context identifier. The resolved organization context is the only authority for owner aggregates.
- Raw bearer claims remain identity inputs only for the binding check enforced by user-service introspection. Route authorization must use the introspected active-role result, not stale role/context claims embedded in the bearer.
- A missing active-role session, revoked active-role session, audience drift, malformed public carrier, or legacy claim-only request is an authorization failure and must be rejected without local fallback.
- If user-service introspection returns a valid active-role session whose role/context differs from stale bearer role/context claims, analytics-service must authorize and scope the request by the introspected active-role session. This is the intended final model, not an `AUTH_MISMATCH`.
- `AUTH_MISMATCH` remains appropriate only when user-service introspection itself rejects the bearer/session binding or returns an invalid/incomplete active-role result.

### Realtime Contract Notes
- `GET /v1/owner/analytics/feedback/global` is a live owner REST surface in the production router. It follows the same `active-role-only` bearer-plus-introspection contract as `/v1/owner/analytics/overview` and `/v1/owner/analytics/stats`, and it does not authorize any owner realtime expansion.
- The manager live WebSocket is a live `active-role-only` surface on the normal boot path. Browser clients must use the shared active-role handshake carrier with bearer proof and active-role session reference in the WebSocket subprotocol list; query-parameter JWT transport and first-message auth bootstrapping are non-canonical.
- The manager live WebSocket admits only an introspected `MANAGER` active role with restaurant context. A stale bearer that says OWNER can still connect if the active-role session introspects to MANAGER; an introspected OWNER active role is rejected with the owner-realtime-forbidden envelope.
- The current manager live stream emits an immediate `analytics.live_status` degraded event with reason `REST_SNAPSHOT_ONLY` after upgrade. It does not yet fan out live order/counter updates from RabbitMQ consumers.
- The live owner analytics contract is organization-scoped REST only: `GET /v1/owner/analytics/overview`, `GET /v1/owner/analytics/stats`, and `GET /v1/owner/analytics/feedback/global`. Older wording about owner comparison or separate owner realtime is stale seed-doc debt and does not authorize a separate owner endpoint or any owner live socket in v0.1.

### §4.1 Freshness Contract
Every analytics REST response (`/overview` and `/stats` for both manager and owner) appends a `freshness` object:

```json
"freshness": {
  "status": "fresh | stale | unavailable",
  "asOf":   "<RFC3339 timestamp>",
  "source": "redis | rollup | replica"
}
```

| `status` | Meaning |
|---|---|
| `fresh` | Response used live Redis counters (7-day TTL window) or real-time data |
| `stale` | Redis missed; response fell back to PostgreSQL daily rollup or read replica |
| `unavailable` | No data exists for the requested range; response is HTTP 200 with zero/empty aggregates |

| `source` | Meaning |
|---|---|
| `redis` | Data came from live Redis counters (`analytics:{restaurantId}:{date}:*` keys, 7-day TTL) |
| `rollup` | Data came from `analytics_daily_rollup` table (PostgreSQL) |
| `replica` | Data came from the read replica or a materialized projection; `asOf` reflects the replica's last sync time |

**Read-path priority for manager overview:**
1. Try `ManagerLiveRepository.GetTodayOverview` (Redis) → `fresh`, `redis`
2. On Redis miss, try `ManagerRollupRepository.GetDailyRollup` (PostgreSQL) → `stale`, `rollup`
3. No data in either source → zeros + empty arrays, `fresh`, `redis` (new restaurant)

**Read-path for manager stats:** `ManagerStatsRepository.GetStats` queries `analytics_daily_rollup` for the period range; reports replica sync timestamp in `asOf`, `source = "replica"`.

**Read-path for owner overview:** `OwnerAggregateRepository.GetOrgOverview` joins `analytics_daily_rollup` with `restaurants` filtered by `organization_id`; `source = "rollup"`.

**Canonical TTL:** Live Redis counter keys retain **7 days** of data (not 48h). See `docs/SRS.md` and Sprint 7 canonical ruling.

## 5. Data Models
### Table: analytics_daily_rollup
| Column | Type | Constraints | Notes |
|---|---|---|---|
| id | UUID | PK | Rollup ID |
| restaurant_id | UUID | FK -> restaurants, NOT NULL | Restaurant UUID |
| date | DATE | NOT NULL | Rollup date |
| total_revenue | DECIMAL(12,2) | DEFAULT 0 | Daily revenue |
| orders_count | INTEGER | DEFAULT 0 | Total orders |
| served_count | INTEGER | DEFAULT 0 | Served orders |
| cancelled_count | INTEGER | DEFAULT 0 | Cancelled orders |
| average_order_value | DECIMAL(10,2) | DEFAULT 0 | Average order value |
| peak_hour | SMALLINT | CHECK 0-23 | Busiest hour |
| created_at | TIMESTAMPTZ | DEFAULT NOW() | Creation timestamp |
| updated_at | TIMESTAMPTZ | DEFAULT NOW() | Last update timestamp |

### Table: analytics_hourly_rollup
| Column | Type | Constraints | Notes |
|---|---|---|---|
| id | UUID | PK | Rollup ID |
| restaurant_id | UUID | FK -> restaurants, NOT NULL | Restaurant UUID |
| date | DATE | NOT NULL | Rollup date |
| hour | SMALLINT | CHECK 0-23, NOT NULL | Hour of day |
| revenue | DECIMAL(12,2) | DEFAULT 0 | Hourly revenue |
| orders_count | INTEGER | DEFAULT 0 | Hourly orders |
| created_at | TIMESTAMPTZ | DEFAULT NOW() | Creation timestamp |

### Table: analytics_item_stats
| Column | Type | Constraints | Notes |
|---|---|---|---|
| id | UUID | PK | Stats ID |
| restaurant_id | UUID | FK -> restaurants, NOT NULL | Restaurant UUID |
| menu_item_id | UUID | FK -> menu_items, NOT NULL | Menu item UUID |
| date | DATE | NOT NULL | Stats date |
| ordered_count | INTEGER | DEFAULT 0 | Times ordered |
| revenue | DECIMAL(12,2) | DEFAULT 0 | Item revenue |
| created_at | TIMESTAMPTZ | DEFAULT NOW() | Creation timestamp |
| updated_at | TIMESTAMPTZ | DEFAULT NOW() | Last update timestamp |

## 6. Events Published
| Exchange | Routing Key | Trigger | Payload Fields |
|---|---|---|---|
| cauppo.analytics | analytics.daily_rollup_completed | Daily rollup job completes | restaurantId, date, totalRevenue, ordersCount, servedCount, cancelledCount, averageOrderValue, peakHour |

## 7. Events Consumed
No RabbitMQ event consumer is currently started from `cmd/server/main.go`. The table below is the intended consumer contract for the service once ingestion workers are wired into the boot path.

| Exchange | Routing Key | Handler Action |
|---|---|---|
| cauppo.orders | order.created | Increment live counters and item stats for one placed order |
| cauppo.orders | order.status_changed | Update active and served counters and push manager live updates |
| cauppo.orders | order.cancelled | Decrement active counts and increment cancelled counts |
| cauppo.feedback | feedback.submitted | Maintain feedback metrics for manager and owner views |
| cauppo.menu | menu_item.created | Initialize item analytics rows |
| cauppo.menu | menu_item.deleted | Archive item analytics lineage |
| cauppo.menu | category.deleted | Repair orphaned category aggregates |
| cauppo.menu | extra.deleted | Keep attribution views consistent |
| cauppo.orders | promo.redeemed | Track promotion usage and discount impact |
| cauppo.subscriptions | subscription.created | Feed owner business KPIs |
| cauppo.subscriptions | subscription.renewed | Feed owner business KPIs |
| cauppo.payments | payment.succeeded | Feed owner business KPIs |

### Shared Table-Order Event Semantics
- Analytics treats a placed table order as one order for counters, revenue, cancellation, feedback eligibility, and rollups.
- Optional `tableSessionId`, `participationMode`, `participantUserIds`, `participantSections`, or readiness-derived placement metadata are read-model dimensions only.
- Participant metadata must not create split-payment authority, per-participant ledger authority, same-waiter assignment semantics, or multiple analytics orders from one placed table order.
- Customer/order-service authorization remains outside analytics-service; analytics consumers must never use event participant metadata as auth authority.

## 8. Dependencies
### Upstream (services this service calls)
| Service | Purpose | Contract Location |
|---|---|---|
| user-service | `POST /internal/v1/auth/active-role/introspect` for protected REST and manager live WebSocket authorization after local bearer verification | project_management/SYSTEM_ARCHITECTURE.md §2.3.1, §3.1.2 |
| user-service | `POST /internal/v1/organizations/restaurants:batch-resolve` for restaurant-to-organization mapping in owner aggregation and repair flows | project_management/SYSTEM_ARCHITECTURE.md §2.4, §3.1 |

### Downstream (services that call this service)
| Service | Via | Purpose |
|---|---|---|
| frontend | HTTPS REST and WebSocket | Manager and owner analytics views plus manager live dashboard |
| observability workflows | RabbitMQ | Rollup-completion workflow trigger |

## 9. Coding Standards
- Packages use lower-case nouns; exported symbols use PascalCase; internal helpers use camelCase.
- HTTP failures must map to the shared error shape from SYSTEM_ARCHITECTURE.md §5.2, and WebSocket messages must use typed envelopes.
- Logs must be structured JSON with timestamp, service, level, message, traceId, restaurantId, organizationId, eventType, rollupDate, and path.
- Test files live under tests/ and cover public handlers, event-consumer behavior, and schema boundaries rather than repository-private details.

## 10. Testing Strategy
| Test Type | Tooling | Location | Notes |
|---|---|---|---|
| Integration | go test | tests/integration | Repository fallback, rollup/read-path, and report-query flows |
| Contract | go test | tests/contract | Protected REST, active-role authorization, response shape, and websocket message contracts |
| Benchmark | go test -bench | tests/benchmarks | Report queries and future counter/websocket fan-out paths |

### Task Mode Classification Guide
| Scenario | Task Mode | Rationale |
|---|---|---|
| Config, scaffold, env setup | NO-TEST | Structural or wiring changes with no observable behavior |
| New HTTP endpoint | CONTRACT-TDD | Request and response behavior is the contract surface |
| Business rule (e.g., rollup generation, peak-hour logic) | BDD-TDD | Aggregation rules have precise pass/fail outcomes |
| Cross-service API change | CONTRACT-CDC | frontend and observability consumers depend on these contracts |
| UI page or component | IMPLEMENT-FIRST | Not applicable in this backend service |

## 11. Infrastructure
| Requirement | Value |
|---|---|
| Database | cauppo_analytics + cauppo_analytics_read |
| Redis | Yes |
| RabbitMQ | Yes |
| MinIO/R2 | No |
| SMTP (Mailpit/Resend) | No |
| Internal port | 8083 |

## 12. Environment Variables
| Variable | Required | Description |
|---|---|---|
| CAUPPO_ENV | Yes | Runtime environment: development, test, staging, or production |
| PORT | Yes | HTTP bind port; default 8083 |
| DATABASE_URL | Yes | Primary PostgreSQL connection string for cauppo_analytics |
| ANALYTICS_READ_REPLICA_URL | Yes | Read-replica PostgreSQL connection string |
| REDIS_URL | Yes | Redis connection string for live counters |
| RABBITMQ_URL | Yes | RabbitMQ broker connection string |
| ZITADEL_ISSUER_URL | Yes | Zitadel OIDC issuer URL |
| ZITADEL_JWKS_URL | Yes | Zitadel JWKS URL used for local bearer verification |
| ZITADEL_AUDIENCE | Yes | Expected real project audience value for the shared frontend bearer; configure the value Zitadel actually emits for the requested `urn:zitadel:iam:org:project:id:{projectId}:aud` scope rather than assuming the literal alias `cauppo-api` |
| USER_SERVICE_INTERNAL_URL | Yes | Base URL for user-service internal endpoints |
| ANALYTICS_SERVICE_PROOF_ONLY_ACTIVE_ROLE_REST_ENABLED | No | Historical proof-lane flag; production boot forces REST active-role-only and this must not be used to restore legacy fallback |
| ANALYTICS_SERVICE_PROOF_ONLY_ACTIVE_ROLE_WEBSOCKET_ENABLED | No | Historical proof-lane flag; normal WebSocket runtime requires the shared bearer-plus-active-role carrier and must not accept query-token auth |

The test environment also accepts service-prefixed aliases such as `ANALYTICS_SERVICE_DATABASE_URL`, `ANALYTICS_SERVICE_REDIS_URL`, `ANALYTICS_SERVICE_RABBITMQ_URL`, `ANALYTICS_SERVICE_ZITADEL_ISSUER`, `ANALYTICS_SERVICE_ZITADEL_JWKS_URL`, `ANALYTICS_SERVICE_JWT_AUDIENCE`, and `ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL` when `CAUPPO_ENV=test`.
