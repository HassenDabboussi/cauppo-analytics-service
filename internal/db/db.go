package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pools holds the primary and read-replica analytics database pools.
type Pools struct {
	Primary     *pgxpool.Pool
	ReadReplica *pgxpool.Pool
}

// Connect builds a pgx pool for any analytics Postgres DSN.
//
// analytics-service uses identical pool setup for both the write primary and the
// read-replica. Heavy historical queries should bind to the replica pool.
func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse pgx pool config: %w", err)
	}

	connectedPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	return connectedPool, nil
}

// ConnectAll creates primary and read-replica pools using the same connection setup.
func ConnectAll(ctx context.Context, primaryDSN string, readReplicaDSN string) (Pools, error) {
	primary, err := Connect(ctx, primaryDSN)
	if err != nil {
		return Pools{}, fmt.Errorf("connect primary analytics database: %w", err)
	}

	readReplica, err := Connect(ctx, readReplicaDSN)
	if err != nil {
		primary.Close()
		return Pools{}, fmt.Errorf("connect analytics read replica: %w", err)
	}

	return Pools{
		Primary:     primary,
		ReadReplica: readReplica,
	}, nil
}

// Close releases any open database pools.
func (p Pools) Close() {
	if p.Primary != nil {
		p.Primary.Close()
	}

	if p.ReadReplica != nil && p.ReadReplica != p.Primary {
		p.ReadReplica.Close()
	}
}
