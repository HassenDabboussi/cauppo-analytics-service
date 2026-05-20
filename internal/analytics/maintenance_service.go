package analytics

import (
	"context"
	"fmt"
	"strings"
	"time"

	analyticsdb "github.com/cauppo/analytics-service/internal/db"
	"github.com/cauppo/analytics-service/internal/integrations/userservice"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RestaurantAnalyticsMaintainer interface {
	EnsureRestaurantScope(ctx context.Context, restaurantID string) error
	RefreshRestaurantAnalytics(ctx context.Context, restaurantID string, startDate string, endDate string) error
}

type ProjectionRepairClient interface {
	BatchRestaurantSnapshots(ctx context.Context, restaurantIDs []string) ([]userservice.RestaurantSnapshot, error)
	BatchStaffSnapshots(ctx context.Context, restaurantIDs []string) ([]userservice.StaffAssignmentSnapshot, error)
}

type MaintenanceService struct {
	primary       *pgxpool.Pool
	readReplica   *pgxpool.Pool
	writeRepo     ProjectionWriteRepository
	contextReader RestaurantAnalyticsContextReader
	repairClient  ProjectionRepairClient
	syncName      string
}

func NewMaintenanceService(primary *pgxpool.Pool, readReplica *pgxpool.Pool, repairClient ProjectionRepairClient) *MaintenanceService {
	return &MaintenanceService{
		primary:       primary,
		readReplica:   readReplica,
		writeRepo:     NewPgxProjectionWriteRepository(primary),
		contextReader: NewPgxRestaurantContextRepository(primary),
		repairClient:  repairClient,
		syncName:      analyticsdb.DefaultAnalyticsReplicaSyncName,
	}
}

func (service *MaintenanceService) EnsureRestaurantScope(ctx context.Context, restaurantID string) error {
	trimmedRestaurantID := strings.TrimSpace(restaurantID)
	if trimmedRestaurantID == "" {
		return nil
	}
	if service == nil || service.primary == nil || service.writeRepo == nil {
		return nil
	}

	if _, exists, err := service.contextReader.GetRestaurantAnalyticsContext(ctx, trimmedRestaurantID); err != nil {
		return fmt.Errorf("read restaurant analytics context: %w", err)
	} else if exists {
		return nil
	}

	if service.repairClient == nil {
		return nil
	}

	restaurants, err := service.repairClient.BatchRestaurantSnapshots(ctx, []string{trimmedRestaurantID})
	if err != nil {
		return fmt.Errorf("repair restaurant projection %s: %w", trimmedRestaurantID, err)
	}

	for _, restaurant := range restaurants {
		if err := service.writeRepo.UpsertRestaurantProjection(ctx, RestaurantProjectionRecord{
			RestaurantID:   strings.TrimSpace(restaurant.RestaurantID),
			OrganizationID: strings.TrimSpace(restaurant.OrganizationID),
			Name:           strings.TrimSpace(restaurant.Name),
			Timezone:       strings.TrimSpace(restaurant.Timezone),
			ServiceMode:    strings.TrimSpace(restaurant.ServiceMode),
			IsActive:       restaurant.IsActive,
			LastEventID:    "maintenance-repair",
		}); err != nil {
			return fmt.Errorf("upsert repaired restaurant projection %s: %w", restaurant.RestaurantID, err)
		}
	}

	staffAssignments, err := service.repairClient.BatchStaffSnapshots(ctx, []string{trimmedRestaurantID})
	if err != nil {
		return fmt.Errorf("repair staff projection %s: %w", trimmedRestaurantID, err)
	}

	for _, assignment := range staffAssignments {
		if err := service.writeRepo.UpsertStaffProjection(ctx, StaffProjectionRecord{
			StaffAssignmentID: strings.TrimSpace(assignment.StaffAssignmentID),
			OrganizationID:    strings.TrimSpace(assignment.OrganizationID),
			RestaurantID:      strings.TrimSpace(assignment.RestaurantID),
			UserID:            strings.TrimSpace(assignment.UserID),
			FullName:          strings.TrimSpace(assignment.FullName),
			Role:              strings.TrimSpace(assignment.Role),
			EmploymentStatus:  strings.TrimSpace(assignment.EmploymentStatus),
			IsActive:          assignment.IsActive,
		}); err != nil {
			return fmt.Errorf("upsert repaired staff projection %s: %w", assignment.StaffAssignmentID, err)
		}
	}

	return nil
}

func (service *MaintenanceService) RefreshRestaurantAnalytics(ctx context.Context, restaurantID string, startDate string, endDate string) error {
	trimmedRestaurantID := strings.TrimSpace(restaurantID)
	if trimmedRestaurantID == "" {
		return nil
	}
	if service == nil || service.primary == nil {
		return nil
	}

	if err := service.EnsureRestaurantScope(ctx, trimmedRestaurantID); err != nil {
		return err
	}

	restaurantContext, exists, err := service.contextReader.GetRestaurantAnalyticsContext(ctx, trimmedRestaurantID)
	if err != nil {
		return fmt.Errorf("load restaurant context for analytics refresh: %w", err)
	}
	if !exists {
		return nil
	}

	if err := validateTimezone(restaurantContext.Timezone); err != nil {
		return err
	}

	if err := service.recalculateServiceDates(ctx, trimmedRestaurantID, restaurantContext.Timezone); err != nil {
		return err
	}

	serviceDates, err := service.listServiceDates(ctx, trimmedRestaurantID, startDate, endDate)
	if err != nil {
		return err
	}

	if len(serviceDates) == 0 {
		return nil
	}

	rollupWorker := NewRollupFlushWorker(NewPgxRollupFactReader(service.primary), service.writeRepo)
	dailyFinalizer := NewDailyRollupFinalizer(NewPgxRollupFactReader(service.primary), service.writeRepo)

	for _, serviceDate := range serviceDates {
		if err := rollupWorker.FlushServiceDate(ctx, trimmedRestaurantID, serviceDate); err != nil {
			return fmt.Errorf("flush rollups for %s on %s: %w", trimmedRestaurantID, serviceDate, err)
		}

		if err := dailyFinalizer.FinalizeServiceDate(ctx, DailyFinalizerRestaurant{
			RestaurantID:   trimmedRestaurantID,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantName: restaurantContext.RestaurantName,
			Timezone:       firstNonEmpty(restaurantContext.Timezone, "UTC"),
			ServiceMode:    restaurantContext.ServiceMode,
		}, serviceDate); err != nil {
			return fmt.Errorf("finalize daily rollup for %s on %s: %w", trimmedRestaurantID, serviceDate, err)
		}
	}

	if service.readReplica != nil {
		if _, err := analyticsdb.SyncAnalyticsReplica(ctx, service.primary, service.readReplica, service.syncName); err != nil {
			return fmt.Errorf("sync analytics replica for %s: %w", trimmedRestaurantID, err)
		}
	}

	return nil
}

func (service *MaintenanceService) listServiceDates(ctx context.Context, restaurantID string, startDate string, endDate string) ([]string, error) {
	if service == nil || service.primary == nil {
		return nil, nil
	}

	const q = `
		SELECT DISTINCT service_date::text
		FROM analytics_order_facts
		WHERE restaurant_id = $1
		  AND ($2 = '' OR service_date >= $2::date)
		  AND ($3 = '' OR service_date <= $3::date)
		ORDER BY service_date ASC`

	rows, err := service.primary.Query(ctx, q, restaurantID, strings.TrimSpace(startDate), strings.TrimSpace(endDate))
	if err != nil {
		return nil, fmt.Errorf("query analytics service dates: %w", err)
	}
	defer rows.Close()

	result := make([]string, 0)
	for rows.Next() {
		var serviceDate string
		if err := rows.Scan(&serviceDate); err != nil {
			return nil, fmt.Errorf("scan analytics service date: %w", err)
		}
		result = append(result, serviceDate)
	}

	return result, rows.Err()
}

func (service *MaintenanceService) recalculateServiceDates(ctx context.Context, restaurantID string, timezone string) error {
	if service == nil || service.primary == nil {
		return nil
	}

	const q = `
		UPDATE analytics_order_facts
		SET service_date = ((occurred_at AT TIME ZONE $2)::date)
		WHERE restaurant_id = $1`

	if _, err := service.primary.Exec(ctx, q, restaurantID, firstNonEmpty(strings.TrimSpace(timezone), "UTC")); err != nil {
		return fmt.Errorf("recalculate service dates for %s: %w", restaurantID, err)
	}

	return nil
}

func validateTimezone(timezone string) error {
	_, err := time.LoadLocation(firstNonEmpty(strings.TrimSpace(timezone), "UTC"))
	if err != nil {
		return fmt.Errorf("load restaurant timezone %q: %w", timezone, err)
	}

	return nil
}
