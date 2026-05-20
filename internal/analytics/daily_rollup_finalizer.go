package analytics

import (
	"context"
	"time"
)

type DailyFinalizerRestaurant struct {
	RestaurantID   string
	OrganizationID string
	RestaurantName string
	Timezone       string
	ServiceMode    string
}

type DailyFinalizerOrderFact struct {
	OrganizationID string
	RestaurantID   string
	OccurredAt     time.Time
	Status         string
	TotalAmount    float64
}

type DailyRollupFactReader interface {
	ListOrderFactsForRestaurant(ctx context.Context, restaurantID string) ([]DailyFinalizerOrderFact, error)
}

type dailyRollupWriteSink interface {
	UpsertDailyRollup(ctx context.Context, record DailyRollupWriteRecord) error
}

type DailyRollupFinalizer struct {
	reader DailyRollupFactReader
	writer dailyRollupWriteSink
}

func NewDailyRollupFinalizer(reader DailyRollupFactReader, writer dailyRollupWriteSink) *DailyRollupFinalizer {
	return &DailyRollupFinalizer{
		reader: reader,
		writer: writer,
	}
}

func (finalizer *DailyRollupFinalizer) FinalizeServiceDate(ctx context.Context, restaurant DailyFinalizerRestaurant, serviceDate string) error {
	if finalizer == nil || finalizer.reader == nil || finalizer.writer == nil {
		return nil
	}

	location, err := time.LoadLocation(restaurant.Timezone)
	if err != nil {
		return err
	}

	orderFacts, err := finalizer.reader.ListOrderFactsForRestaurant(ctx, restaurant.RestaurantID)
	if err != nil {
		return err
	}

	filtered := make([]DailyFinalizerOrderFact, 0, len(orderFacts))
	for _, fact := range orderFacts {
		if fact.OccurredAt.In(location).Format("2006-01-02") != serviceDate {
			continue
		}

		filtered = append(filtered, fact)
	}

	if len(filtered) == 0 {
		return nil
	}

	totalRevenue := 0.0
	servedCount := 0
	cancelledCount := 0
	hourlyRevenue := map[int]float64{}

	for _, fact := range filtered {
		totalRevenue += fact.TotalAmount
		if isServedStatus(fact.Status) {
			servedCount++
		}
		if isCancelledStatus(fact.Status) {
			cancelledCount++
		}

		localHour := fact.OccurredAt.In(location).Hour()
		hourlyRevenue[localHour] += fact.TotalAmount
	}

	var peakHour *int
	peakRevenue := -1.0
	for hour, revenue := range hourlyRevenue {
		if revenue > peakRevenue || (revenue == peakRevenue && peakHour != nil && hour < *peakHour) {
			peakRevenue = revenue
			resolvedHour := hour
			peakHour = &resolvedHour
		}
	}

	averageOrderValue := 0.0
	if len(filtered) > 0 {
		averageOrderValue = totalRevenue / float64(len(filtered))
	}

	return finalizer.writer.UpsertDailyRollup(ctx, DailyRollupWriteRecord{
		RestaurantID:      restaurant.RestaurantID,
		OrganizationID:    restaurant.OrganizationID,
		Date:              serviceDate,
		RestaurantName:    restaurant.RestaurantName,
		Timezone:          restaurant.Timezone,
		ServiceMode:       restaurant.ServiceMode,
		TotalRevenue:      totalRevenue,
		OrdersCount:       len(filtered),
		ServedCount:       servedCount,
		CancelledCount:    cancelledCount,
		AverageOrderValue: averageOrderValue,
		PeakHour:          peakHour,
	})
}
