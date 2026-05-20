package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/cauppo/analytics-service/internal/config"
	analyticsdb "github.com/cauppo/analytics-service/internal/db"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		var missingEnvErr *config.MissingEnvError
		if errors.As(err, &missingEnvErr) {
			fmt.Fprintln(os.Stderr, "missing required environment variables:")
			for _, name := range missingEnvErr.Missing {
				fmt.Fprintln(os.Stderr, "-", name)
			}
			os.Exit(1)
		}

		fmt.Fprintf(os.Stderr, "loading config: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pools, err := analyticsdb.ConnectAll(ctx, cfg.DatabaseURL, cfg.AnalyticsReadReplicaURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connecting analytics pools: %v\n", err)
		os.Exit(1)
	}
	defer pools.Close()

	result, err := analyticsdb.SyncAnalyticsReplica(ctx, pools.Primary, pools.ReadReplica, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "sync analytics replica: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(
		os.Stdout,
		"synced analytics replica at %s with %d copied tables\n",
		result.LastSyncedAt.Format(time.RFC3339),
		len(result.TableRowCounts),
	)
}
