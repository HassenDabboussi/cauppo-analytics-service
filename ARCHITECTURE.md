# Analytics Service ARCHITECTURE.md
Version: 0.1.2
Date: 2026-04-21
Language: Go
Framework: Gin 1.12.0

## 1. Service Responsibility
analytics-service owns real-time manager KPIs, historical restaurant and organization rollups, and the manager-only live analytics stream. It does not own order, menu, feedback, or user authority, and it does not provide owner realtime sockets in v0.1. Its primary responsibilities are event ingestion, Redis live counters, and PostgreSQL rollup storage with a dedicated read path.

### Runtime Status (2025-07-26)
- All five documented analytics REST endpoints are mounted from the production router and wired to real repository implementations: `GET /v1/manager/analytics/overview`, `GET /v1/manager/analytics/stats`, `GET /v1/owner/analytics/overview`, `GET /v1/owner/analytics/stats`, and `GET /v1/owner/analytics/feedback/global`.
- Manager overview: Redis-backed live counters (`RedisManagerLiveRepository`) with fallback to PostgreSQL daily rollup (`PgxManagerRollupRepository`) when Redis misses.
- Manager stats: PostgreSQL period aggregates via `PgxManagerStatsRepository`, reporting actual replica sync timestamp in freshness metadata.
- Owner overview: PostgreSQL org-scoped aggregation across restaurants via `PgxOwnerAggregateRepository`, scoped by `organization_id` from JWT claims.
- The four overview and stats endpoints append a canonical `freshness` object — see §4.1.
- Event consumers and rollup persistence workers are not started from `cmd/server/main.go` yet.
- The manager live WebSocket route exists only behind an explicit proof-only runtime gate. It is not mounted on the normal boot path while Sprint 18 live runtime remains `legacy-only`.
- Protected analytics routes intentionally trust only Zitadel-verifiable bearer tokens for the configured shared API project audience value minted by Zitadel when the client requests `urn:zitadel:iam:org:project:id:{projectId}:aud`. A locally signed user-service scoped token, a token minted for a service-local audience such as `user-service`, a token carrying only the logical alias `cauppo-api` when runtime is configured differently, or a token missing selected role/context claims is non-canonical for analytics-service and must be rejected as `401 invalid bearer token`.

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
├── contracts/
│   ├── events/
│   └── ws/
├── internal/
  │   ├── analytics/
│   ├── cache/
│   ├── config/
│   ├── db/
│   ├── domain/
│   ├── events/
│   ├── handler/
│   ├── http/
│   ├── integrations/
│   ├── lib/
│   ├── middleware/
│   ├── persistence/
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

### Internal Endpoints (if any)
No canonical internal REST endpoints are exposed by analytics-service in v0.1.

### Authorization Claim Contract
- Manager routes require `role=MANAGER` and restaurant scope from `restaurantId` or `contextId` with restaurant context.
- Owner routes require `role=OWNER` and organization scope from `organizationId` or `contextId` with organization context.
- analytics-service does not perform a request-path fallback lookup to user-service when those claims are absent. Missing audience, audience drift from the configured real project audience value, or missing scope claims is an auth-contract failure at issuance time, not an analytics read-path concern.

### Sprint 17 Lane B Planning Notes
- `GET /v1/owner/analytics/feedback/global` is a mounted owner REST surface in the production router. Sprint 17 planning keeps it REST-only and rollout-blocked for future active-role migration; this package does not authorize owner realtime expansion.
- The manager live WebSocket remains a blocked migration seam on the normal boot path. Its shared-carrier handshake is available only when the explicit proof-only websocket gate is enabled; `docs/api-contracts.md` still documents JWT via query parameter or first message, while the approved active-role target requires a future, explicitly planned handshake carrier and cutover sequence after bearer verification plus user-service introspection.
- `project_management/SYSTEM_ARCHITECTURE.md` and `docs/SRS.md` still describe owner comparison and per-restaurant analytics capability, but the service-local consumer surface authority for this planning lane remains `GET /v1/owner/analytics/overview`, `GET /v1/owner/analytics/stats`, and `GET /v1/owner/analytics/feedback/global` only. This wording mismatch remains blocked planning debt and does not authorize a separate owner endpoint or any owner live socket.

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
| Exchange | Routing Key | Handler Action |
|---|---|---|
| cauppo.orders | order.created | Increment live counters and item stats |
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

## 8. Dependencies
### Upstream (services this service calls)
| Service | Purpose | Contract Location |
|---|---|---|
| user-service | Resolve restaurant-to-organization mappings for owner aggregation | project_management/SYSTEM_ARCHITECTURE.md §2.4 |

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
| Integration | go test | tests/integration | Event-to-counter, rollup, and report-query flows |
| Contract | go test | tests/contract | Consumed event schemas and websocket message contracts |
| Benchmark | go test -bench | tests/benchmarks | Counter updates, report queries, and websocket fan-out |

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
| ZITADEL_AUDIENCE | Yes | Expected real project audience value for the shared frontend bearer; configure the value Zitadel actually emits for the requested `urn:zitadel:iam:org:project:id:{projectId}:aud` scope rather than assuming the literal alias `cauppo-api` |
| USER_SERVICE_INTERNAL_URL | Yes | Base URL for user-service internal endpoints |
| ANALYTICS_SERVICE_PROOF_ONLY_ACTIVE_ROLE_WEBSOCKET_ENABLED | No | Proof-lane runtime gate for mounting `/v1/manager/analytics/live`; leave unset or `false` on the normal boot path while live runtime remains `legacy-only` |
| ANALYTICS_LIVE_TTL_HOURS | Yes | TTL for live counter retention |
