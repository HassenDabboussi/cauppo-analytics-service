package analytics

import (
	"context"
	"testing"
	"time"

	"github.com/cauppo/analytics-service/internal/consumer"
)

type projectionEventHandlerRepoSpy struct {
	restaurants         []RestaurantProjectionRecord
	staff               []StaffProjectionRecord
	menuItems           []MenuItemProjectionRecord
	extras              []ExtraProjectionRecord
	recentActivity      []RecentActivityRecord
	feedbackSubmissions []FeedbackSubmissionRecord
}

func (spy *projectionEventHandlerRepoSpy) RecordProcessedEvent(context.Context, ProcessedEventRecord) error {
	return nil
}

func (spy *projectionEventHandlerRepoSpy) ClaimProcessedEvent(context.Context, ProcessedEventRecord) (bool, error) {
	return true, nil
}

func (spy *projectionEventHandlerRepoSpy) UpsertRestaurantProjection(_ context.Context, record RestaurantProjectionRecord) error {
	spy.restaurants = append(spy.restaurants, record)
	return nil
}

func (spy *projectionEventHandlerRepoSpy) UpsertStaffProjection(_ context.Context, record StaffProjectionRecord) error {
	spy.staff = append(spy.staff, record)
	return nil
}

func (spy *projectionEventHandlerRepoSpy) UpsertMenuItemProjection(_ context.Context, record MenuItemProjectionRecord) error {
	spy.menuItems = append(spy.menuItems, record)
	return nil
}

func (spy *projectionEventHandlerRepoSpy) UpsertExtraProjection(_ context.Context, record ExtraProjectionRecord) error {
	spy.extras = append(spy.extras, record)
	return nil
}

func (spy *projectionEventHandlerRepoSpy) UpsertOrderFact(context.Context, OrderFactRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) InsertOrderItemFact(context.Context, OrderItemFactRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) InsertOrderExtraFact(context.Context, OrderExtraFactRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertRecentOrder(context.Context, RecentOrderRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) AppendRecentActivity(_ context.Context, record RecentActivityRecord) error {
	spy.recentActivity = append(spy.recentActivity, record)
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertReplicaSyncState(context.Context, ReplicaSyncStateRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertDailyRollup(context.Context, DailyRollupWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertHourlyRollup(context.Context, HourlyRollupWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertItemStats(context.Context, ItemStatsWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertCategoryRollup(context.Context, CategoryRollupWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertExtraStats(context.Context, ExtraStatsWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertStatusRollup(context.Context, StatusRollupWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) UpsertFeedbackDailyRollup(context.Context, FeedbackDailyRollupWriteRecord) error {
	return nil
}
func (spy *projectionEventHandlerRepoSpy) IncrementFeedbackDailyRollup(_ context.Context, record FeedbackSubmissionRecord) error {
	spy.feedbackSubmissions = append(spy.feedbackSubmissions, record)
	return nil
}

func TestRestaurantLifecycleHandlerProjectsRestaurantAndActivity(t *testing.T) {
	repository := &projectionEventHandlerRepoSpy{}
	factory := NewProjectionEventHandlerFactory(nil)

	err := factory.RestaurantLifecycleHandler("restaurant_updated")(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-rest-001",
		EventType:  "restaurant.updated",
		OccurredAt: time.Date(2026, time.May, 18, 14, 0, 0, 0, time.UTC),
		Payload: mustJSONRawMessage(t, map[string]any{
			"organizationId": "org-001",
			"restaurantId":   "rest-001",
			"name":           "North Branch",
			"timezone":       "Africa/Tunis",
			"serviceMode":    "WAITER",
			"isActive":       true,
		}),
	})
	if err != nil {
		t.Fatalf("RestaurantLifecycleHandler returned error: %v", err)
	}
	if len(repository.restaurants) != 1 {
		t.Fatalf("restaurants = %d, want %d", len(repository.restaurants), 1)
	}
	if len(repository.recentActivity) != 1 {
		t.Fatalf("recent activity = %d, want %d", len(repository.recentActivity), 1)
	}
}

func TestStaffLifecycleHandlerProjectsStaffAndActivity(t *testing.T) {
	repository := &projectionEventHandlerRepoSpy{}
	factory := NewProjectionEventHandlerFactory(nil)

	err := factory.StaffLifecycleHandler("staff_updated")(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-staff-001",
		EventType:  "staff.updated",
		OccurredAt: time.Date(2026, time.May, 18, 14, 15, 0, 0, time.UTC),
		Payload: mustJSONRawMessage(t, map[string]any{
			"organizationId":    "org-001",
			"restaurantId":      "rest-001",
			"staffAssignmentId": "staff-001",
			"userId":            "user-001",
			"fullName":          "Sami",
			"role":              "WAITER",
			"employmentStatus":  "ACTIVE",
			"isActive":          true,
		}),
	})
	if err != nil {
		t.Fatalf("StaffLifecycleHandler returned error: %v", err)
	}
	if len(repository.staff) != 1 {
		t.Fatalf("staff projections = %d, want %d", len(repository.staff), 1)
	}
}

func TestMenuAndExtraLifecycleHandlersProjectCatalog(t *testing.T) {
	repository := &projectionEventHandlerRepoSpy{}
	factory := NewProjectionEventHandlerFactory(nil)

	err := factory.MenuItemLifecycleHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-item-001",
		EventType:  "menu_item.updated",
		OccurredAt: time.Now().UTC(),
		Payload: mustJSONRawMessage(t, map[string]any{
			"menuItemId":   "item-001",
			"restaurantId": "rest-001",
			"categoryId":   "cat-001",
			"categoryName": "Appetizers",
			"name":         "Spring Rolls",
			"price":        7.5,
			"extraIds":     []string{"extra-001"},
			"isActive":     true,
		}),
	})
	if err != nil {
		t.Fatalf("MenuItemLifecycleHandler returned error: %v", err)
	}

	err = factory.ExtraLifecycleHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-extra-001",
		EventType:  "extra.updated",
		OccurredAt: time.Now().UTC(),
		Payload: mustJSONRawMessage(t, map[string]any{
			"restaurantId": "rest-001",
			"extraId":      "extra-001",
			"name":         "Extra Cheese",
			"price":        1.5,
			"isActive":     true,
		}),
	})
	if err != nil {
		t.Fatalf("ExtraLifecycleHandler returned error: %v", err)
	}

	if len(repository.menuItems) != 1 {
		t.Fatalf("menu item projections = %d, want %d", len(repository.menuItems), 1)
	}
	if len(repository.extras) != 1 {
		t.Fatalf("extra projections = %d, want %d", len(repository.extras), 1)
	}
}

func TestFeedbackSubmittedHandlerIncrementsRollupAndActivity(t *testing.T) {
	repository := &projectionEventHandlerRepoSpy{}
	factory := NewProjectionEventHandlerFactory(restaurantAnalyticsContextReaderStub{
		ok: true,
		record: RestaurantAnalyticsContext{
			OrganizationID: "org-001",
			RestaurantID:   "rest-001",
			Timezone:       "Africa/Tunis",
		},
	})

	err := factory.FeedbackSubmittedHandler()(context.Background(), repository, consumer.RawEnvelope{
		EventID:    "evt-feedback-001",
		EventType:  "feedback.submitted",
		OccurredAt: time.Now().UTC(),
		Payload: mustJSONRawMessage(t, map[string]any{
			"feedbackId":     "fb-001",
			"organizationId": "org-001",
			"restaurantId":   "rest-001",
			"customerId":     "cust-001",
			"orderId":        "ord-001",
			"rating":         5,
			"commentPresent": true,
			"submittedAt":    "2026-05-18T12:45:00Z",
		}),
	})
	if err != nil {
		t.Fatalf("FeedbackSubmittedHandler returned error: %v", err)
	}
	if len(repository.feedbackSubmissions) != 1 {
		t.Fatalf("feedback submissions = %d, want %d", len(repository.feedbackSubmissions), 1)
	}
	if len(repository.recentActivity) != 1 {
		t.Fatalf("recent activity = %d, want %d", len(repository.recentActivity), 1)
	}
}
