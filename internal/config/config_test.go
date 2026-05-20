package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadUsesApprovedAnalyticsServiceIsolatedTestEnv(t *testing.T) {
	t.Setenv("CAUPPO_ENV", "test")
	t.Setenv("CAUPPO_TEST_ENV_APPROVED", "true")
	t.Setenv("CAUPPO_ENV_PROVENANCE", "isolated-test")
	t.Setenv("DATABASE_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics")
	t.Setenv("ANALYTICS_SERVICE_PORT", "8083")
	t.Setenv("ANALYTICS_SERVICE_DATABASE_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_test")
	t.Setenv("ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_read_test")
	t.Setenv("ANALYTICS_SERVICE_REDIS_URL", "redis://localhost:6379/1")
	t.Setenv("ANALYTICS_SERVICE_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/test")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_ISSUER_URL", "http://localhost:8080")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_JWKS_URL", "http://localhost:8080/oauth/v2/keys")
	t.Setenv("ANALYTICS_SERVICE_JWT_AUDIENCE", "cauppo-api")
	t.Setenv("ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL", "http://localhost:3001/internal/v1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.DatabaseURL != "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_test" {
		t.Fatalf("DatabaseURL = %q, want analytics-service test database", cfg.DatabaseURL)
	}
	if cfg.AnalyticsReadReplicaURL != "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_read_test" {
		t.Fatalf("AnalyticsReadReplicaURL = %q, want analytics-service read replica test database", cfg.AnalyticsReadReplicaURL)
	}
}

func TestLoadRejectsUnapprovedAnalyticsServiceTestRuntime(t *testing.T) {
	t.Setenv("CAUPPO_ENV", "test")
	t.Setenv("CAUPPO_TEST_ENV_APPROVED", "")
	t.Setenv("CAUPPO_ENV_PROVENANCE", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want approval guard failure")
	}
	if !strings.Contains(err.Error(), "CAUPPO_TEST_ENV_APPROVED=true") {
		t.Fatalf("Load() error = %q, want approval guard", err.Error())
	}
}

func TestLoadRejectsNonTestAnalyticsDatabaseInTestEnv(t *testing.T) {
	t.Setenv("CAUPPO_ENV", "test")
	t.Setenv("CAUPPO_TEST_ENV_APPROVED", "true")
	t.Setenv("CAUPPO_ENV_PROVENANCE", "isolated-test")
	t.Setenv("ANALYTICS_SERVICE_PORT", "8083")
	t.Setenv("ANALYTICS_SERVICE_DATABASE_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics")
	t.Setenv("ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_read")
	t.Setenv("ANALYTICS_SERVICE_REDIS_URL", "redis://localhost:6379/1")
	t.Setenv("ANALYTICS_SERVICE_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/test")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_ISSUER_URL", "http://localhost:8080")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_JWKS_URL", "http://localhost:8080/oauth/v2/keys")
	t.Setenv("ANALYTICS_SERVICE_JWT_AUDIENCE", "cauppo-api")
	t.Setenv("ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL", "http://localhost:3001/internal/v1")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want _test database guard failure")
	}
	if !strings.Contains(err.Error(), "_test database") {
		t.Fatalf("Load() error = %q, want _test database guard", err.Error())
	}
}

func TestLoadRequiresExplicitAnalyticsAuthValuesInApprovedIsolatedTestRuntime(t *testing.T) {
	t.Setenv("CAUPPO_ENV", "test")
	t.Setenv("CAUPPO_TEST_ENV_APPROVED", "true")
	t.Setenv("CAUPPO_ENV_PROVENANCE", "isolated-test")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_ISSUER", "")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_ISSUER_URL", "")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_JWKS_URL", "")
	t.Setenv("ANALYTICS_SERVICE_JWT_AUDIENCE", "")
	t.Setenv("ANALYTICS_SERVICE_ZITADEL_AUDIENCE", "")
	t.Setenv("ZITADEL_ISSUER", "")
	t.Setenv("ZITADEL_ISSUER_URL", "")
	t.Setenv("ZITADEL_JWKS_URL", "")
	t.Setenv("JWT_AUDIENCE", "")
	t.Setenv("ZITADEL_AUDIENCE", "")
	t.Setenv("ANALYTICS_SERVICE_PORT", "8083")
	t.Setenv("ANALYTICS_SERVICE_DATABASE_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_test")
	t.Setenv("ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL", "postgresql://postgres:postgres@localhost:5432/cauppo_analytics_read_test")
	t.Setenv("ANALYTICS_SERVICE_REDIS_URL", "redis://localhost:6379/1")
	t.Setenv("ANALYTICS_SERVICE_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/test")
	t.Setenv("ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL", "http://localhost:3001/internal/v1")

	manifestPath := filepath.Join(t.TempDir(), "retired.auth-manifest.env")
	if err := os.WriteFile(manifestPath, []byte(strings.Join([]string{
		"CAUPPO_AUTH_MANIFEST_VERSION=1",
		"CAUPPO_ENV=test",
		"CAUPPO_ENV_PROVENANCE=isolated-test",
		"USER_SERVICE_ZITADEL_ISSUER=http://auth.cauppo.localhost:8088",
		"USER_SERVICE_ZITADEL_JWKS_URL=http://auth.cauppo.localhost/oauth/v2/keys",
		"ZITADEL_SHARED_PROJECT_AUDIENCE=367520670034165769",
		"",
	}, "\n")), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	t.Setenv("CAUPPO_AUTH_MANIFEST_FILE", manifestPath)

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want explicit auth value guard failure")
	}
	if !strings.Contains(err.Error(), "JWT_AUDIENCE") {
		t.Fatalf("Load() error = %q, want explicit JWT_AUDIENCE requirement", err.Error())
	}
	if !strings.Contains(err.Error(), "ZITADEL_ISSUER") {
		t.Fatalf("Load() error = %q, want explicit ZITADEL_ISSUER requirement", err.Error())
	}
	if !strings.Contains(err.Error(), "ZITADEL_JWKS_URL") {
		t.Fatalf("Load() error = %q, want explicit ZITADEL_JWKS_URL requirement", err.Error())
	}
}
