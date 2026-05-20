package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	analyticsdb "github.com/cauppo/analytics-service/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

type restaurantSnapshot struct {
	RestaurantID   string
	OrganizationID string
	Name           string
	Timezone       string
	ServiceMode    string
	IsActive       bool
}

type staffAssignmentSnapshot struct {
	OrganizationID    string
	RestaurantID      string
	StaffAssignmentID string
	UserID            string
	FullName          string
	Role              string
	EmploymentStatus  string
	IsActive          bool
}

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

	userServiceDatabaseURL := firstNonEmpty(
		os.Getenv("USER_SERVICE_DATABASE_URL"),
		os.Getenv("USER_DATABASE_URL"),
	)
	if strings.TrimSpace(userServiceDatabaseURL) == "" {
		fmt.Fprintln(os.Stderr, "USER_SERVICE_DATABASE_URL is required")
		os.Exit(1)
	}

	restaurantIDs := uniqueNonEmpty(os.Args[1:])
	if len(restaurantIDs) == 0 {
		fmt.Fprintln(os.Stderr, "at least one restaurant id is required")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	analyticsPool, err := analyticsdb.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connecting analytics primary: %v\n", err)
		os.Exit(1)
	}
	defer analyticsPool.Close()

	userPool, err := analyticsdb.Connect(ctx, userServiceDatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connecting user-service database: %v\n", err)
		os.Exit(1)
	}
	defer userPool.Close()

	restaurants, err := fetchRestaurantSnapshots(ctx, userPool, restaurantIDs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fetch restaurant snapshots: %v\n", err)
		os.Exit(1)
	}

	staffAssignments, err := fetchStaffSnapshots(ctx, userPool, restaurantIDs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fetch staff snapshots: %v\n", err)
		os.Exit(1)
	}

	repository := analytics.NewPgxProjectionWriteRepository(analyticsPool)
	rollupFactReader := analytics.NewPgxRollupFactReader(analyticsPool)
	rollupWorker := analytics.NewRollupFlushWorker(rollupFactReader, repository)
	dailyFinalizer := analytics.NewDailyRollupFinalizer(rollupFactReader, repository)

	for _, record := range restaurants {
		if err := repository.UpsertRestaurantProjection(ctx, analytics.RestaurantProjectionRecord{
			RestaurantID:   record.RestaurantID,
			OrganizationID: record.OrganizationID,
			Name:           record.Name,
			Timezone:       firstNonEmpty(strings.TrimSpace(record.Timezone), "UTC"),
			ServiceMode:    strings.TrimSpace(record.ServiceMode),
			IsActive:       record.IsActive,
			LastEventID:    "projection-repair",
		}); err != nil {
			fmt.Fprintf(os.Stderr, "upsert restaurant projection %s: %v\n", record.RestaurantID, err)
			os.Exit(1)
		}
	}

	for _, record := range staffAssignments {
		if err := repository.UpsertStaffProjection(ctx, analytics.StaffProjectionRecord{
			StaffAssignmentID: record.StaffAssignmentID,
			OrganizationID:    record.OrganizationID,
			RestaurantID:      record.RestaurantID,
			UserID:            record.UserID,
			FullName:          record.FullName,
			Role:              strings.TrimSpace(record.Role),
			EmploymentStatus:  strings.TrimSpace(record.EmploymentStatus),
			IsActive:          record.IsActive,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "upsert staff projection %s: %v\n", record.StaffAssignmentID, err)
			os.Exit(1)
		}
	}

	for _, restaurant := range restaurants {
		serviceDates, err := fetchServiceDates(ctx, analyticsPool, restaurant.RestaurantID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fetch service dates for %s: %v\n", restaurant.RestaurantID, err)
			os.Exit(1)
		}

		for _, serviceDate := range serviceDates {
			if err := rollupWorker.FlushServiceDate(ctx, restaurant.RestaurantID, serviceDate); err != nil {
				fmt.Fprintf(os.Stderr, "flush rollups for %s on %s: %v\n", restaurant.RestaurantID, serviceDate, err)
				os.Exit(1)
			}
			if err := dailyFinalizer.FinalizeServiceDate(ctx, analytics.DailyFinalizerRestaurant{
				RestaurantID:   restaurant.RestaurantID,
				OrganizationID: restaurant.OrganizationID,
				RestaurantName: restaurant.Name,
				Timezone:       firstNonEmpty(strings.TrimSpace(restaurant.Timezone), "UTC"),
				ServiceMode:    strings.TrimSpace(restaurant.ServiceMode),
			}, serviceDate); err != nil {
				fmt.Fprintf(os.Stderr, "finalize daily rollup for %s on %s: %v\n", restaurant.RestaurantID, serviceDate, err)
				os.Exit(1)
			}
		}
	}

	fmt.Fprintf(
		os.Stdout,
		"repaired projections for %d restaurants and %d staff assignments\n",
		len(restaurants),
		len(staffAssignments),
	)
}

func fetchRestaurantSnapshots(ctx context.Context, pool *pgxpool.Pool, restaurantIDs []string) ([]restaurantSnapshot, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, organization_id, name, COALESCE(timezone, 'UTC'), service_mode, is_active
		FROM restaurants
		WHERE id = ANY($1::uuid[])
	`, restaurantIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []restaurantSnapshot
	for rows.Next() {
		var record restaurantSnapshot
		if err := rows.Scan(
			&record.RestaurantID,
			&record.OrganizationID,
			&record.Name,
			&record.Timezone,
			&record.ServiceMode,
			&record.IsActive,
		); err != nil {
			return nil, err
		}
		result = append(result, record)
	}

	return result, rows.Err()
}

func fetchStaffSnapshots(ctx context.Context, pool *pgxpool.Pool, restaurantIDs []string) ([]staffAssignmentSnapshot, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			r.organization_id,
			ur.context_id,
			ur.id,
			ur.user_id,
			u.name,
			ur.role::text,
			CASE WHEN ur.is_active THEN 'ACTIVE' ELSE 'INACTIVE' END AS employment_status,
			ur.is_active
		FROM user_roles ur
		JOIN users u ON u.id = ur.user_id
		JOIN restaurants r ON r.id = ur.context_id
		WHERE ur.context_type = 'RESTAURANT'
		  AND ur.context_id = ANY($1::uuid[])
		  AND ur.role IN ('WAITER', 'CHEF', 'CASHIER', 'MANAGER')
	`, restaurantIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []staffAssignmentSnapshot
	for rows.Next() {
		var record staffAssignmentSnapshot
		if err := rows.Scan(
			&record.OrganizationID,
			&record.RestaurantID,
			&record.StaffAssignmentID,
			&record.UserID,
			&record.FullName,
			&record.Role,
			&record.EmploymentStatus,
			&record.IsActive,
		); err != nil {
			return nil, err
		}
		result = append(result, record)
	}

	return result, rows.Err()
}

func fetchServiceDates(ctx context.Context, pool *pgxpool.Pool, restaurantID string) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT service_date::text
		FROM analytics_order_facts
		WHERE restaurant_id = $1
		ORDER BY service_date ASC
	`, restaurantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []string
	for rows.Next() {
		var serviceDate string
		if err := rows.Scan(&serviceDate); err != nil {
			return nil, err
		}
		result = append(result, serviceDate)
	}

	return result, rows.Err()
}

func uniqueNonEmpty(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))

	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}

	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}

	return ""
}
