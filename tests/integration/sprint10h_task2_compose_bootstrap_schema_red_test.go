//go:build compose
// +build compose

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	composeBootstrapCommandTimeout = 120 * time.Second
	composeBootstrapAdminDSN       = "postgresql://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable"
)

var composeBootstrapSchemaDatabases = []string{
	"cauppo_menu_test",
	"cauppo_orders_test",
	"cauppo_analytics_test",
	"cauppo_analytics_read_test",
}

func TestComposeBackedBootstrap_RequiresGoServiceSchemaInitBeforeTrustingMenuOrderAnalyticsDatabases(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)
	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)

	runner.runCompose(t,
		"up",
		"-d",
		"--wait",
		"--wait-timeout",
		"60",
		"postgres",
		"menu-service-db-init",
		"order-service-db-init",
		"analytics-service-db-init",
	)

	counts := composeBootstrapReadSchemaCounts(t, composeBootstrapSchemaDatabases)
	missingSchemas := make([]string, 0, len(composeBootstrapSchemaDatabases))
	for _, databaseName := range composeBootstrapSchemaDatabases {
		if counts[databaseName] == 0 {
			missingSchemas = append(missingSchemas, databaseName)
		}
	}

	if len(missingSchemas) > 0 {
		t.Fatalf("%s", strings.Join([]string{
			"Compose-backed isolated-test preconditions left the Go-service _test databases without migrated application tables.",
			fmt.Sprintf("Missing schemas: %s", strings.Join(missingSchemas, ", ")),
			fmt.Sprintf("Observed public table counts: %s", composeBootstrapFormatCounts(composeBootstrapSchemaDatabases, counts)),
			"Expected trusted isolated-test state: menu-service-db-init, order-service-db-init, analytics-service-db-init, and the analytics read-store must be schema-ready before the Go lane can trust compose-backed verification.",
			"Observed bootstrap path: approved isolated-test compose-backed preconditions reached the real schema-init services, but one or more Go-service migrations had not completed before these public tables were checked.",
		}, "\n"))
	}
}

type composeBootstrapRunner struct {
	repoRoot       string
	composeEnvFile string
	dockerBinary   string
}

func newComposeBootstrapRunner(repoRoot string, composeEnvFile string) composeBootstrapRunner {
	dockerBinary := "docker"
	if runtime.GOOS == "windows" {
		dockerBinary = "docker.exe"
	}

	return composeBootstrapRunner{
		repoRoot:       repoRoot,
		composeEnvFile: composeEnvFile,
		dockerBinary:   dockerBinary,
	}
}

func (runner composeBootstrapRunner) baseComposeArgs() []string {
	return []string{"compose", "--env-file", runner.composeEnvFile}
}

func (runner composeBootstrapRunner) runCompose(t *testing.T, args ...string) {
	t.Helper()
	runner.runDocker(t, append(runner.baseComposeArgs(), args...), false)
}

func (runner composeBootstrapRunner) runComposeAllowFailure(t *testing.T, args ...string) {
	t.Helper()
	runner.runDocker(t, append(runner.baseComposeArgs(), args...), true)
}

func (runner composeBootstrapRunner) runDocker(t *testing.T, args []string, allowFailure bool) (string, string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), composeBootstrapCommandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, runner.dockerBinary, args...)
	cmd.Dir = runner.repoRoot

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		err = ctx.Err()
	}

	if !allowFailure && err != nil {
		t.Fatalf("%s", composeBootstrapFormatCommandFailure(runner.dockerBinary, args, stdout.String(), stderr.String(), err))
	}

	return stdout.String(), stderr.String(), err
}

func composeBootstrapFormatCommandFailure(binary string, args []string, stdout string, stderr string, err error) string {
	fragments := []string{
		fmt.Sprintf("command failed: %s %s", binary, strings.Join(args, " ")),
	}

	trimmedStdout := strings.TrimSpace(stdout)
	if trimmedStdout != "" {
		fragments = append(fragments, "stdout:\n"+trimmedStdout)
	}

	trimmedStderr := strings.TrimSpace(stderr)
	if trimmedStderr != "" {
		fragments = append(fragments, "stderr:\n"+trimmedStderr)
	}

	if err != nil {
		fragments = append(fragments, "error: "+err.Error())
	}

	return strings.Join(fragments, "\n\n")
}

func composeBootstrapReadSchemaCounts(t *testing.T, databaseNames []string) map[string]int {
	t.Helper()

	counts := make(map[string]int, len(databaseNames))
	for _, databaseName := range databaseNames {
		counts[databaseName] = composeBootstrapPublicTableCount(t, databaseName)
	}

	return counts
}

func composeBootstrapPublicTableCount(t *testing.T, databaseName string) int {
	t.Helper()

	config, err := pgxpool.ParseConfig(composeBootstrapAdminDSN)
	if err != nil {
		t.Fatalf("parse postgres admin dsn: %v", err)
	}
	config.ConnConfig.Database = databaseName

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("open postgres pool for %s: %v", databaseName, err)
	}
	defer pool.Close()

	var count int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_type = 'BASE TABLE'
	`).Scan(&count)
	if err != nil {
		t.Fatalf("query public table count for %s: %v", databaseName, err)
	}

	return count
}

func composeBootstrapFormatCounts(databaseNames []string, counts map[string]int) string {
	parts := make([]string, 0, len(databaseNames))
	for _, databaseName := range databaseNames {
		parts = append(parts, fmt.Sprintf("%s=%d", databaseName, counts[databaseName]))
	}

	return strings.Join(parts, ", ")
}

func composeBootstrapRepoRoot(t *testing.T) string {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve current test file path")
	}

	return filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", ".."))
}

func composeBootstrapAssertApprovedIsolatedTestEnvFile(t *testing.T, envFile string) {
	t.Helper()

	content, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read isolated-test env file %s: %v", envFile, err)
	}

	values := composeBootstrapParseEnvText(string(content))
	assertComposeBootstrapEnvValue(t, envFile, values, "CAUPPO_ENV", "test")
	assertComposeBootstrapEnvValue(t, envFile, values, "CAUPPO_ENV_PROVENANCE", "isolated-test")
	assertComposeBootstrapEnvValue(t, envFile, values, "CAUPPO_TEST_ENV_APPROVED", "true")

	for _, key := range []string{
		"MENU_SERVICE_DATABASE_URL",
		"ORDER_SERVICE_DATABASE_URL",
		"ANALYTICS_SERVICE_DATABASE_URL",
		"ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL",
	} {
		value := strings.TrimSpace(values[key])
		if value == "" {
			t.Fatalf("%s must declare %s for compose-backed isolated-test verification", envFile, key)
		}
		if !strings.Contains(value, "_test") {
			t.Fatalf("%s must keep %s on a _test database for compose-backed isolated-test verification; got %q", envFile, key, value)
		}
	}
}

func composeBootstrapParseEnvText(content string) map[string]string {
	values := make(map[string]string)

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		separatorIndex := strings.Index(line, "=")
		if separatorIndex <= 0 {
			continue
		}

		key := strings.TrimSpace(line[:separatorIndex])
		value := strings.TrimSpace(line[separatorIndex+1:])
		value = strings.Trim(value, "\"'")
		values[key] = value
	}

	return values
}

func assertComposeBootstrapEnvValue(t *testing.T, envFile string, values map[string]string, key string, want string) {
	t.Helper()

	if got := strings.TrimSpace(values[key]); got != want {
		t.Fatalf("%s must declare %s=%s for compose-backed isolated-test verification; got %q", envFile, key, want, got)
	}
}
