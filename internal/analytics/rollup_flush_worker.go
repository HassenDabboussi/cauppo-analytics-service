package analytics

import (
	"context"
	"sort"
	"strings"
)

type RollupOrderFact struct {
	OrderID        string
	OrganizationID string
	RestaurantID   string
	ServiceDate    string
	OccurredHour   int
	Status         string
	TotalAmount    float64
}

type RollupOrderItemFact struct {
	OrganizationID string
	RestaurantID   string
	MenuItemID     string
	MenuItemName   string
	CategoryID     string
	CategoryName   string
	Quantity       int
	LineTotal      float64
}

type RollupOrderExtraFact struct {
	OrganizationID string
	RestaurantID   string
	ExtraID        string
	ExtraName      string
	Quantity       int
	TotalPrice     float64
}

type RollupFactReader interface {
	ListOrderFactsByServiceDate(ctx context.Context, restaurantID string, serviceDate string) ([]RollupOrderFact, error)
	ListOrderItemFactsByServiceDate(ctx context.Context, restaurantID string, serviceDate string) ([]RollupOrderItemFact, error)
	ListOrderExtraFactsByServiceDate(ctx context.Context, restaurantID string, serviceDate string) ([]RollupOrderExtraFact, error)
}

type rollupWriteSink interface {
	UpsertHourlyRollup(ctx context.Context, record HourlyRollupWriteRecord) error
	UpsertItemStats(ctx context.Context, record ItemStatsWriteRecord) error
	UpsertCategoryRollup(ctx context.Context, record CategoryRollupWriteRecord) error
	UpsertExtraStats(ctx context.Context, record ExtraStatsWriteRecord) error
	UpsertStatusRollup(ctx context.Context, record StatusRollupWriteRecord) error
}

type RollupFlushWorker struct {
	reader RollupFactReader
	writer rollupWriteSink
}

func NewRollupFlushWorker(reader RollupFactReader, writer rollupWriteSink) *RollupFlushWorker {
	return &RollupFlushWorker{
		reader: reader,
		writer: writer,
	}
}

func (worker *RollupFlushWorker) FlushServiceDate(ctx context.Context, restaurantID string, serviceDate string) error {
	if worker == nil || worker.reader == nil || worker.writer == nil {
		return nil
	}

	orderFacts, err := worker.reader.ListOrderFactsByServiceDate(ctx, restaurantID, serviceDate)
	if err != nil {
		return err
	}
	if len(orderFacts) == 0 {
		return nil
	}

	itemFacts, err := worker.reader.ListOrderItemFactsByServiceDate(ctx, restaurantID, serviceDate)
	if err != nil {
		return err
	}
	extraFacts, err := worker.reader.ListOrderExtraFactsByServiceDate(ctx, restaurantID, serviceDate)
	if err != nil {
		return err
	}

	organizationID := orderFacts[0].OrganizationID
	for _, record := range buildHourlyRollups(orderFacts, organizationID, restaurantID, serviceDate) {
		if err := worker.writer.UpsertHourlyRollup(ctx, record); err != nil {
			return err
		}
	}
	for _, record := range buildStatusRollups(orderFacts, organizationID, restaurantID, serviceDate) {
		if err := worker.writer.UpsertStatusRollup(ctx, record); err != nil {
			return err
		}
	}
	for _, record := range buildItemStats(itemFacts, organizationID, restaurantID, serviceDate) {
		if err := worker.writer.UpsertItemStats(ctx, record); err != nil {
			return err
		}
	}
	for _, record := range buildCategoryRollups(itemFacts, organizationID, restaurantID, serviceDate) {
		if err := worker.writer.UpsertCategoryRollup(ctx, record); err != nil {
			return err
		}
	}
	for _, record := range buildExtraStats(extraFacts, organizationID, restaurantID, serviceDate) {
		if err := worker.writer.UpsertExtraStats(ctx, record); err != nil {
			return err
		}
	}

	return nil
}

func buildHourlyRollups(orderFacts []RollupOrderFact, organizationID string, restaurantID string, serviceDate string) []HourlyRollupWriteRecord {
	byHour := map[int]*HourlyRollupWriteRecord{}

	for _, fact := range orderFacts {
		entry := byHour[fact.OccurredHour]
		if entry == nil {
			entry = &HourlyRollupWriteRecord{
				RestaurantID:   restaurantID,
				OrganizationID: organizationID,
				Date:           serviceDate,
				Hour:           fact.OccurredHour,
			}
			byHour[fact.OccurredHour] = entry
		}

		entry.Revenue += fact.TotalAmount
		entry.OrdersCount++
		if isActiveStatus(fact.Status) {
			entry.ActiveOrdersCount++
		}
		if isServedStatus(fact.Status) {
			entry.ServedOrdersCount++
		}
		if isCancelledStatus(fact.Status) {
			entry.CancelledOrdersCount++
		}
	}

	records := make([]HourlyRollupWriteRecord, 0, len(byHour))
	for _, record := range byHour {
		records = append(records, *record)
	}

	sort.Slice(records, func(left, right int) bool {
		return records[left].Hour < records[right].Hour
	})

	return records
}

func buildItemStats(itemFacts []RollupOrderItemFact, organizationID string, restaurantID string, serviceDate string) []ItemStatsWriteRecord {
	type key struct {
		menuItemID string
	}

	byItem := map[key]*ItemStatsWriteRecord{}
	for _, fact := range itemFacts {
		itemKey := key{menuItemID: fact.MenuItemID}
		entry := byItem[itemKey]
		if entry == nil {
			entry = &ItemStatsWriteRecord{
				RestaurantID:   restaurantID,
				OrganizationID: organizationID,
				MenuItemID:     fact.MenuItemID,
				MenuItemName:   fact.MenuItemName,
				CategoryID:     fact.CategoryID,
				CategoryName:   fact.CategoryName,
				Date:           serviceDate,
			}
			byItem[itemKey] = entry
		}

		entry.OrderedCount += fact.Quantity
		entry.Revenue += fact.LineTotal
	}

	records := make([]ItemStatsWriteRecord, 0, len(byItem))
	for _, record := range byItem {
		records = append(records, *record)
	}

	sort.Slice(records, func(left, right int) bool {
		if records[left].Revenue == records[right].Revenue {
			return records[left].MenuItemID < records[right].MenuItemID
		}
		return records[left].Revenue > records[right].Revenue
	})

	return records
}

func buildCategoryRollups(itemFacts []RollupOrderItemFact, organizationID string, restaurantID string, serviceDate string) []CategoryRollupWriteRecord {
	type key struct {
		categoryID string
	}

	byCategory := map[key]*CategoryRollupWriteRecord{}
	for _, fact := range itemFacts {
		categoryKey := key{categoryID: fact.CategoryID}
		entry := byCategory[categoryKey]
		if entry == nil {
			entry = &CategoryRollupWriteRecord{
				RestaurantID:   restaurantID,
				OrganizationID: organizationID,
				CategoryID:     fact.CategoryID,
				CategoryName:   fact.CategoryName,
				Date:           serviceDate,
			}
			byCategory[categoryKey] = entry
		}

		entry.OrderedCount += fact.Quantity
		entry.Revenue += fact.LineTotal
	}

	records := make([]CategoryRollupWriteRecord, 0, len(byCategory))
	for _, record := range byCategory {
		records = append(records, *record)
	}

	sort.Slice(records, func(left, right int) bool {
		if records[left].Revenue == records[right].Revenue {
			return records[left].CategoryID < records[right].CategoryID
		}
		return records[left].Revenue > records[right].Revenue
	})

	return records
}

func buildExtraStats(extraFacts []RollupOrderExtraFact, organizationID string, restaurantID string, serviceDate string) []ExtraStatsWriteRecord {
	type key struct {
		extraID string
	}

	byExtra := map[key]*ExtraStatsWriteRecord{}
	for _, fact := range extraFacts {
		extraKey := key{extraID: fact.ExtraID}
		entry := byExtra[extraKey]
		if entry == nil {
			entry = &ExtraStatsWriteRecord{
				RestaurantID:   restaurantID,
				OrganizationID: organizationID,
				ExtraID:        fact.ExtraID,
				ExtraName:      fact.ExtraName,
				Date:           serviceDate,
			}
			byExtra[extraKey] = entry
		}

		entry.OrderedCount += fact.Quantity
		entry.Revenue += fact.TotalPrice
	}

	records := make([]ExtraStatsWriteRecord, 0, len(byExtra))
	for _, record := range byExtra {
		records = append(records, *record)
	}

	sort.Slice(records, func(left, right int) bool {
		if records[left].Revenue == records[right].Revenue {
			return records[left].ExtraID < records[right].ExtraID
		}
		return records[left].Revenue > records[right].Revenue
	})

	return records
}

func buildStatusRollups(orderFacts []RollupOrderFact, organizationID string, restaurantID string, serviceDate string) []StatusRollupWriteRecord {
	byStatus := map[string]*StatusRollupWriteRecord{}
	for _, fact := range orderFacts {
		status := normalizeRollupStatus(fact.Status)
		entry := byStatus[status]
		if entry == nil {
			entry = &StatusRollupWriteRecord{
				RestaurantID:   restaurantID,
				OrganizationID: organizationID,
				Date:           serviceDate,
				Status:         status,
			}
			byStatus[status] = entry
		}

		entry.OrdersCount++
		entry.Revenue += fact.TotalAmount
	}

	records := make([]StatusRollupWriteRecord, 0, len(byStatus))
	for _, record := range byStatus {
		records = append(records, *record)
	}

	sort.Slice(records, func(left, right int) bool {
		return records[left].Status < records[right].Status
	})

	return records
}

func normalizeRollupStatus(status string) string {
	normalized := strings.ToUpper(strings.TrimSpace(status))
	if normalized == "" {
		return "UNKNOWN"
	}

	return normalized
}

func isActiveStatus(status string) bool {
	switch normalizeRollupStatus(status) {
	case "PENDING", "ACCEPTED", "PREPARING", "READY", "ON_THE_WAY", "IN_PROGRESS":
		return true
	default:
		return false
	}
}

func isServedStatus(status string) bool {
	return normalizeRollupStatus(status) == "SERVED"
}

func isCancelledStatus(status string) bool {
	return normalizeRollupStatus(status) == "CANCELLED"
}
