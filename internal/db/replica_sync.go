package db

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultAnalyticsReplicaSyncName = "analytics-read-replica"

var analyticsReplicaSyncTables = []string{
	"analytics_events_processed",
	"analytics_restaurants",
	"analytics_menu_items",
	"analytics_extras",
	"analytics_staff_members",
	"analytics_recent_orders",
	"analytics_recent_activity",
	"analytics_order_facts",
	"analytics_order_item_facts",
	"analytics_order_extra_facts",
	"analytics_daily_rollup",
	"analytics_hourly_rollup",
	"analytics_item_stats",
	"analytics_category_rollup",
	"analytics_extra_stats",
	"analytics_status_rollup",
	"analytics_feedback_daily_rollup",
	"analytics_replica_sync_state",
}

type ReplicaSyncResult struct {
	SyncName             string
	LastSyncedAt         time.Time
	PrimaryHighWatermark time.Time
	ReplicaHighWatermark time.Time
	TableRowCounts       map[string]int
}

func SyncAnalyticsReplica(ctx context.Context, primary *pgxpool.Pool, replica *pgxpool.Pool, syncName string) (ReplicaSyncResult, error) {
	if primary == nil {
		return ReplicaSyncResult{}, fmt.Errorf("primary analytics pool is required")
	}
	if replica == nil {
		return ReplicaSyncResult{}, fmt.Errorf("replica analytics pool is required")
	}
	if strings.TrimSpace(syncName) == "" {
		syncName = DefaultAnalyticsReplicaSyncName
	}

	primaryHighWatermark, err := queryDatabaseNow(ctx, primary)
	if err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("query primary watermark: %w", err)
	}

	tx, err := replica.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("begin replica transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, fmt.Sprintf("TRUNCATE %s RESTART IDENTITY CASCADE", strings.Join(analyticsReplicaSyncTables, ", "))); err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("truncate replica analytics tables: %w", err)
	}

	rowCounts := make(map[string]int, len(analyticsReplicaSyncTables))
	for _, tableName := range analyticsReplicaSyncTables {
		if tableName == "analytics_replica_sync_state" {
			continue
		}

		count, err := copyTableRows(ctx, primary, tx, tableName)
		if err != nil {
			return ReplicaSyncResult{}, fmt.Errorf("copy %s: %w", tableName, err)
		}
		rowCounts[tableName] = count
	}

	replicaHighWatermark, err := queryDatabaseNow(ctx, replica)
	if err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("query replica watermark: %w", err)
	}

	lastSyncedAt := time.Now().UTC()
	detailsJSON, err := json.Marshal(map[string]any{
		"mode":        "deterministic-copy",
		"tableCounts": rowCounts,
	})
	if err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("marshal replica sync details: %w", err)
	}

	const upsertSyncState = `
		INSERT INTO analytics_replica_sync_state (
			sync_name, primary_high_watermark, replica_high_watermark, last_synced_at, status, details
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb)
		ON CONFLICT (sync_name) DO UPDATE
		SET primary_high_watermark = EXCLUDED.primary_high_watermark,
		    replica_high_watermark = EXCLUDED.replica_high_watermark,
		    last_synced_at = EXCLUDED.last_synced_at,
		    status = EXCLUDED.status,
		    details = EXCLUDED.details`

	if _, err := tx.Exec(ctx, upsertSyncState, syncName, primaryHighWatermark, replicaHighWatermark, lastSyncedAt, "healthy", detailsJSON); err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("upsert replica sync state: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ReplicaSyncResult{}, fmt.Errorf("commit replica transaction: %w", err)
	}

	rowCounts["analytics_replica_sync_state"] = 1

	return ReplicaSyncResult{
		SyncName:             syncName,
		LastSyncedAt:         lastSyncedAt,
		PrimaryHighWatermark: primaryHighWatermark,
		ReplicaHighWatermark: replicaHighWatermark,
		TableRowCounts:       rowCounts,
	}, nil
}

func queryDatabaseNow(ctx context.Context, pool *pgxpool.Pool) (time.Time, error) {
	var now time.Time
	if err := pool.QueryRow(ctx, "SELECT NOW()").Scan(&now); err != nil {
		return time.Time{}, err
	}

	return now.UTC(), nil
}

func copyTableRows(ctx context.Context, primary *pgxpool.Pool, replicaTx pgx.Tx, tableName string) (int, error) {
	rows, err := primary.Query(ctx, fmt.Sprintf("SELECT * FROM %s", tableName))
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	fieldDescriptions := rows.FieldDescriptions()
	if len(fieldDescriptions) == 0 {
		return 0, nil
	}

	columnNames := make([]string, 0, len(fieldDescriptions))
	placeholders := make([]string, 0, len(fieldDescriptions))
	for index, field := range fieldDescriptions {
		columnNames = append(columnNames, quoteIdentifier(field.Name))
		placeholders = append(placeholders, fmt.Sprintf("$%d", index+1))
	}

	insertSQL := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		tableName,
		strings.Join(columnNames, ", "),
		strings.Join(placeholders, ", "),
	)

	count := 0
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return count, err
		}
		if _, err := replicaTx.Exec(ctx, insertSQL, values...); err != nil {
			return count, err
		}
		count++
	}

	if err := rows.Err(); err != nil {
		return count, err
	}

	return count, nil
}

func quoteIdentifier(identifier string) string {
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}

type pgxExecQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func ReadReplicaSyncTimestamp(ctx context.Context, db pgxExecQuerier, syncName string) (time.Time, error) {
	if db == nil {
		return time.Time{}, nil
	}
	if strings.TrimSpace(syncName) == "" {
		syncName = DefaultAnalyticsReplicaSyncName
	}

	var lastSyncedAt *time.Time
	err := db.QueryRow(ctx, `
		SELECT last_synced_at
		FROM analytics_replica_sync_state
		WHERE sync_name = $1
		LIMIT 1
	`, syncName).Scan(&lastSyncedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	if lastSyncedAt == nil {
		return time.Time{}, nil
	}

	return lastSyncedAt.UTC(), nil
}
