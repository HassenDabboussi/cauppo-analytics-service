package db

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeReplicaSyncQuerier struct {
	row pgx.Row
}

func (f fakeReplicaSyncQuerier) QueryRow(context.Context, string, ...any) pgx.Row {
	return f.row
}

func (f fakeReplicaSyncQuerier) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

type fakeReplicaSyncRow struct {
	scan func(dest ...any) error
}

func (f fakeReplicaSyncRow) Scan(dest ...any) error {
	return f.scan(dest...)
}

func TestReadReplicaSyncTimestampReturnsUTCValue(t *testing.T) {
	want := time.Date(2026, time.May, 17, 15, 30, 45, 0, time.FixedZone("UTC+2", 2*60*60))
	querier := fakeReplicaSyncQuerier{
		row: fakeReplicaSyncRow{
			scan: func(dest ...any) error {
				timestampPtr, ok := dest[0].(**time.Time)
				if !ok {
					t.Fatalf("dest[0] type = %T, want **time.Time", dest[0])
				}
				value := want
				*timestampPtr = &value
				return nil
			},
		},
	}

	got, err := ReadReplicaSyncTimestamp(context.Background(), querier, "")
	if err != nil {
		t.Fatalf("ReadReplicaSyncTimestamp returned error: %v", err)
	}

	if !got.Equal(want.UTC()) {
		t.Fatalf("timestamp = %s, want %s", got.Format(time.RFC3339), want.UTC().Format(time.RFC3339))
	}
}

func TestReadReplicaSyncTimestampReturnsZeroWhenRowMissing(t *testing.T) {
	querier := fakeReplicaSyncQuerier{
		row: fakeReplicaSyncRow{
			scan: func(dest ...any) error {
				return pgx.ErrNoRows
			},
		},
	}

	got, err := ReadReplicaSyncTimestamp(context.Background(), querier, "")
	if err != nil {
		t.Fatalf("ReadReplicaSyncTimestamp returned error: %v", err)
	}

	if !got.IsZero() {
		t.Fatalf("timestamp = %s, want zero value", got.Format(time.RFC3339))
	}
}

func TestReadReplicaSyncTimestampReturnsZeroWhenValueIsNull(t *testing.T) {
	querier := fakeReplicaSyncQuerier{
		row: fakeReplicaSyncRow{
			scan: func(dest ...any) error {
				timestampPtr, ok := dest[0].(**time.Time)
				if !ok {
					t.Fatalf("dest[0] type = %T, want **time.Time", dest[0])
				}
				*timestampPtr = nil
				return nil
			},
		},
	}

	got, err := ReadReplicaSyncTimestamp(context.Background(), querier, "custom-sync")
	if err != nil {
		t.Fatalf("ReadReplicaSyncTimestamp returned error: %v", err)
	}

	if !got.IsZero() {
		t.Fatalf("timestamp = %s, want zero value", got.Format(time.RFC3339))
	}
}
