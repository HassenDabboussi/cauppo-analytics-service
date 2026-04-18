PORT ?= 8083
TEST_ENV_FILE ?= ../envs/.env.test

.PHONY: dev build test host-run-test host-run-test-env-guard compose-backed-test test-env-guard lint health-check

dev:
	go run ./cmd/server

build:
	go build -o ./bin/server ./cmd/server

test-env-guard:
	@if [ "$(TEST_ENV_FILE)" != "../envs/.env.test" ]; then echo "ERROR: analytics-service tests must use ../envs/.env.test."; exit 1; fi
	@if ! grep -Eq '^CAUPPO_ENV=test$$' "$(TEST_ENV_FILE)"; then echo "ERROR: $(TEST_ENV_FILE) must declare CAUPPO_ENV=test."; exit 1; fi
	@if ! grep -Eq '^CAUPPO_ENV_PROVENANCE=isolated-test$$' "$(TEST_ENV_FILE)"; then echo "ERROR: $(TEST_ENV_FILE) must declare CAUPPO_ENV_PROVENANCE=isolated-test."; exit 1; fi
	@if ! grep -Eq '^CAUPPO_TEST_ENV_APPROVED=true$$' "$(TEST_ENV_FILE)"; then echo "ERROR: $(TEST_ENV_FILE) must declare CAUPPO_TEST_ENV_APPROVED=true."; exit 1; fi
	@if ! grep -Eq '^ANALYTICS_SERVICE_DATABASE_URL=.*_test([?].*)?$$' "$(TEST_ENV_FILE)"; then echo "ERROR: ANALYTICS_SERVICE_DATABASE_URL must target a _test database."; exit 1; fi
	@if ! grep -Eq '^ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL=.*_test([?].*)?$$' "$(TEST_ENV_FILE)"; then echo "ERROR: ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL must target a _test database."; exit 1; fi

host-run-test-env-guard: test-env-guard

host-run-test: test-env-guard
	@set -a; . "$(TEST_ENV_FILE)"; set +a; \
	normalize_host_run_url() { \
		printf '%s' "$$1" | sed \
			-e 's#@postgres:#@127.0.0.1:#g' \
			-e 's#@redis:#@127.0.0.1:#g' \
			-e 's#@rabbitmq:#@127.0.0.1:#g' \
			-e 's#://postgres:#://127.0.0.1:#g' \
			-e 's#://redis:#://127.0.0.1:#g' \
			-e 's#://rabbitmq:#://127.0.0.1:#g' \
			-e 's#://user-service:#://127.0.0.1:#g'; \
	}; \
	ANALYTICS_SERVICE_DATABASE_URL="$$(normalize_host_run_url "$${ANALYTICS_SERVICE_DATABASE_URL}")"; \
	ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL="$$(normalize_host_run_url "$${ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL}")"; \
	ANALYTICS_SERVICE_REDIS_URL="$$(normalize_host_run_url "$${ANALYTICS_SERVICE_REDIS_URL}")"; \
	ANALYTICS_SERVICE_RABBITMQ_URL="$$(normalize_host_run_url "$${ANALYTICS_SERVICE_RABBITMQ_URL}")"; \
	ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL="$$(normalize_host_run_url "$${ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL}")"; \
	PORT="$${ANALYTICS_SERVICE_PORT}" \
	DATABASE_URL="$${ANALYTICS_SERVICE_DATABASE_URL}" \
	ANALYTICS_READ_REPLICA_URL="$${ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL}" \
	REDIS_URL="$${ANALYTICS_SERVICE_REDIS_URL}" \
	RABBITMQ_URL="$${ANALYTICS_SERVICE_RABBITMQ_URL}" \
	ZITADEL_ISSUER="$${ANALYTICS_SERVICE_ZITADEL_ISSUER}" \
	ZITADEL_ISSUER_URL="$${ANALYTICS_SERVICE_ZITADEL_ISSUER_URL}" \
	ZITADEL_JWKS_URL="$${ANALYTICS_SERVICE_ZITADEL_JWKS_URL}" \
	JWT_AUDIENCE="$${ANALYTICS_SERVICE_JWT_AUDIENCE}" \
	ZITADEL_AUDIENCE="$${ANALYTICS_SERVICE_ZITADEL_AUDIENCE}" \
	USER_SERVICE_INTERNAL_URL="$${ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL}" \
	go test ./...

compose-backed-test: test-env-guard
	go test -tags=compose ./tests/integration

test: host-run-test

lint:
	go vet ./...

health-check:
	curl --fail --silent http://localhost:$(PORT)/health
