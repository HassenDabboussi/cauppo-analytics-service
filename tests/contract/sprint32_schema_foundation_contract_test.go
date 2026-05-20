package contract_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSprint32SchemaFoundationMigrationContainsRequiredProjectionTables(t *testing.T) {
	migrationPath := filepath.Clean(filepath.Join("..", "..", "migrations", "0002_sprint32_projection_foundations.sql"))
	raw, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration file: %v", err)
	}

	sql := string(raw)

	requiredSnippets := []string{
		"CREATE TABLE IF NOT EXISTS analytics_events_processed",
		"CREATE TABLE IF NOT EXISTS analytics_restaurants",
		"CREATE TABLE IF NOT EXISTS analytics_menu_items",
		"CREATE TABLE IF NOT EXISTS analytics_extras",
		"CREATE TABLE IF NOT EXISTS analytics_staff_members",
		"CREATE TABLE IF NOT EXISTS analytics_recent_orders",
		"CREATE TABLE IF NOT EXISTS analytics_recent_activity",
		"CREATE TABLE IF NOT EXISTS analytics_order_facts",
		"CREATE TABLE IF NOT EXISTS analytics_order_item_facts",
		"CREATE TABLE IF NOT EXISTS analytics_order_extra_facts",
		"CREATE TABLE IF NOT EXISTS analytics_category_rollup",
		"CREATE TABLE IF NOT EXISTS analytics_extra_stats",
		"CREATE TABLE IF NOT EXISTS analytics_status_rollup",
		"CREATE TABLE IF NOT EXISTS analytics_feedback_daily_rollup",
		"CREATE TABLE IF NOT EXISTS analytics_replica_sync_state",
		"ALTER TABLE analytics_daily_rollup",
		"ALTER TABLE analytics_hourly_rollup",
		"ALTER TABLE analytics_item_stats",
	}

	for _, snippet := range requiredSnippets {
		if !strings.Contains(sql, snippet) {
			t.Fatalf("expected migration to contain %q", snippet)
		}
	}
}

func TestSprint32SchemaFoundationMigrationCarriesRequiredColumns(t *testing.T) {
	migrationPath := filepath.Clean(filepath.Join("..", "..", "migrations", "0002_sprint32_projection_foundations.sql"))
	raw, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration file: %v", err)
	}

	sql := string(raw)

	requiredColumns := []string{
		"organization_id TEXT NOT NULL",
		"timezone TEXT NOT NULL",
		"service_mode TEXT",
		"employment_status TEXT NOT NULL",
		"extra_ids JSONB NOT NULL DEFAULT '[]'::jsonb",
		"details JSONB NOT NULL DEFAULT '{}'::jsonb",
		"service_date DATE NOT NULL",
		"category_name TEXT NOT NULL",
		"extra_name TEXT NOT NULL",
		"average_rating NUMERIC(4,2) NOT NULL DEFAULT 0",
		"primary_high_watermark TIMESTAMPTZ",
		"replica_high_watermark TIMESTAMPTZ",
	}

	for _, snippet := range requiredColumns {
		if !strings.Contains(sql, snippet) {
			t.Fatalf("expected migration to contain column snippet %q", snippet)
		}
	}
}

func TestSprint32MenuItemExtraIDsBackfillMigrationLocksContract(t *testing.T) {
	migrationPath := filepath.Clean(filepath.Join("..", "..", "migrations", "0003_backfill_menu_item_extra_ids.sql"))
	raw, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration file: %v", err)
	}

	sql := string(raw)
	requiredSnippets := []string{
		"ALTER TABLE analytics_menu_items",
		"ADD COLUMN IF NOT EXISTS extra_ids JSONB",
		"UPDATE analytics_menu_items",
		"SET extra_ids = '[]'::jsonb",
		"WHERE extra_ids IS NULL",
		"OR extra_ids = 'null'::jsonb",
		"ALTER COLUMN extra_ids SET DEFAULT '[]'::jsonb",
		"ALTER COLUMN extra_ids SET NOT NULL",
	}

	for _, snippet := range requiredSnippets {
		if !strings.Contains(sql, snippet) {
			t.Fatalf("expected backfill migration to contain %q", snippet)
		}
	}
}
