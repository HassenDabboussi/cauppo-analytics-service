package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cauppo/analytics-service/internal/consumer"
)

type RestaurantLifecycleAnalyticsPayload struct {
	OrganizationID string `json:"organizationId"`
	RestaurantID   string `json:"restaurantId"`
	Name           string `json:"name"`
	Timezone       string `json:"timezone"`
	ServiceMode    string `json:"serviceMode"`
	IsActive       bool   `json:"isActive"`
}

type StaffLifecycleAnalyticsPayload struct {
	OrganizationID    string `json:"organizationId"`
	RestaurantID      string `json:"restaurantId"`
	StaffAssignmentID string `json:"staffAssignmentId"`
	UserID            string `json:"userId"`
	FullName          string `json:"fullName"`
	Role              string `json:"role"`
	EmploymentStatus  string `json:"employmentStatus"`
	IsActive          bool   `json:"isActive"`
}

type MenuItemLifecycleAnalyticsPayload struct {
	MenuItemID   string   `json:"menuItemId"`
	RestaurantID string   `json:"restaurantId"`
	CategoryID   string   `json:"categoryId"`
	CategoryName string   `json:"categoryName"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Price        float64  `json:"price"`
	ExtraIDs     []string `json:"extraIds"`
	IsActive     bool     `json:"isActive"`
}

type CategoryLifecycleAnalyticsPayload struct {
	RestaurantID string `json:"restaurantId"`
	CategoryID   string `json:"categoryId"`
	Name         string `json:"name"`
	IsActive     bool   `json:"isActive"`
}

type ExtraLifecycleAnalyticsPayload struct {
	RestaurantID string  `json:"restaurantId"`
	ExtraID      string  `json:"extraId"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	IsActive     bool    `json:"isActive"`
}

type FeedbackSubmittedAnalyticsPayload struct {
	FeedbackID     string `json:"feedbackId"`
	OrganizationID string `json:"organizationId"`
	RestaurantID   string `json:"restaurantId"`
	CustomerID     string `json:"customerId"`
	OrderID        string `json:"orderId"`
	Rating         int    `json:"rating"`
	CommentPresent bool   `json:"commentPresent"`
	SubmittedAt    string `json:"submittedAt"`
}

type ProjectionEventHandlerFactory struct {
	restaurantReader RestaurantAnalyticsContextReader
}

func NewProjectionEventHandlerFactory(restaurantReader RestaurantAnalyticsContextReader) *ProjectionEventHandlerFactory {
	return &ProjectionEventHandlerFactory{restaurantReader: restaurantReader}
}

func (factory *ProjectionEventHandlerFactory) RestaurantLifecycleHandler(activityType string) TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeRestaurantLifecycleAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		if err := repository.UpsertRestaurantProjection(ctx, RestaurantProjectionRecord{
			RestaurantID:   payload.RestaurantID,
			OrganizationID: payload.OrganizationID,
			Name:           payload.Name,
			Timezone:       firstNonEmpty(payload.Timezone, "UTC"),
			ServiceMode:    payload.ServiceMode,
			IsActive:       payload.IsActive,
			LastEventID:    envelope.EventID,
		}); err != nil {
			return err
		}

		return repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   activityType,
			OrganizationID: payload.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.RestaurantID,
			Title:          fmt.Sprintf("Restaurant %s", strings.ReplaceAll(activityType, "_", " ")),
			DetailsJSON: buildRecentActivityDetailsJSON(
				"name", payload.Name,
				"serviceMode", payload.ServiceMode,
				"isActive", payload.IsActive,
			),
			OccurredAt: envelope.OccurredAt.UTC(),
		})
	}
}

func (factory *ProjectionEventHandlerFactory) StaffLifecycleHandler(activityType string) TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeStaffLifecycleAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		if err := repository.UpsertStaffProjection(ctx, StaffProjectionRecord{
			StaffAssignmentID: payload.StaffAssignmentID,
			OrganizationID:    payload.OrganizationID,
			RestaurantID:      payload.RestaurantID,
			UserID:            payload.UserID,
			FullName:          payload.FullName,
			Role:              payload.Role,
			EmploymentStatus:  payload.EmploymentStatus,
			IsActive:          payload.IsActive,
		}); err != nil {
			return err
		}

		return repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   activityType,
			OrganizationID: payload.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.StaffAssignmentID,
			Title:          fmt.Sprintf("Staff %s", strings.ReplaceAll(activityType, "_", " ")),
			DetailsJSON: buildRecentActivityDetailsJSON(
				"fullName", payload.FullName,
				"role", payload.Role,
				"employmentStatus", payload.EmploymentStatus,
				"isActive", payload.IsActive,
			),
			OccurredAt: envelope.OccurredAt.UTC(),
		})
	}
}

func (factory *ProjectionEventHandlerFactory) MenuItemLifecycleHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeMenuItemLifecycleAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		extraIDsJSON, err := json.Marshal(payload.ExtraIDs)
		if err != nil {
			return fmt.Errorf("encode menu_item lifecycle extra ids: %w", err)
		}

		return repository.UpsertMenuItemProjection(ctx, MenuItemProjectionRecord{
			MenuItemID:   payload.MenuItemID,
			RestaurantID: payload.RestaurantID,
			CategoryID:   payload.CategoryID,
			CategoryName: payload.CategoryName,
			Name:         payload.Name,
			Description:  payload.Description,
			Price:        payload.Price,
			ExtraIDsJSON: extraIDsJSON,
			IsActive:     payload.IsActive,
		})
	}
}

func (factory *ProjectionEventHandlerFactory) ExtraLifecycleHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeExtraLifecycleAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		return repository.UpsertExtraProjection(ctx, ExtraProjectionRecord{
			ExtraID:      payload.ExtraID,
			RestaurantID: payload.RestaurantID,
			Name:         payload.Name,
			Price:        payload.Price,
			IsActive:     payload.IsActive,
		})
	}
}

func (factory *ProjectionEventHandlerFactory) CategoryLifecycleHandler(activityType string) TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeCategoryLifecycleAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, "", payload.RestaurantID, "", "")
		if err != nil {
			return err
		}

		return repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   activityType,
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.CategoryID,
			Title:          fmt.Sprintf("Category %s", strings.ReplaceAll(activityType, "_", " ")),
			DetailsJSON: buildRecentActivityDetailsJSON(
				"name", payload.Name,
				"isActive", payload.IsActive,
			),
			OccurredAt: envelope.OccurredAt.UTC(),
		})
	}
}

func (factory *ProjectionEventHandlerFactory) FeedbackSubmittedHandler() TransactionalEventHandler {
	return func(ctx context.Context, repository ProjectionWriteRepository, envelope consumer.RawEnvelope) error {
		payload, err := decodeFeedbackSubmittedAnalyticsPayload(envelope.Payload)
		if err != nil {
			return err
		}

		submittedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(payload.SubmittedAt))
		if err != nil {
			return fmt.Errorf("parse feedback.submitted submittedAt: %w", err)
		}

		restaurantContext, err := factory.resolveRestaurantContext(ctx, payload.OrganizationID, payload.RestaurantID, "", "")
		if err != nil {
			return err
		}

		serviceDate, err := serviceDateForEvent(submittedAt, restaurantContext.Timezone)
		if err != nil {
			return err
		}

		if err := repository.IncrementFeedbackDailyRollup(ctx, FeedbackSubmissionRecord{
			RestaurantID:   payload.RestaurantID,
			OrganizationID: restaurantContext.OrganizationID,
			Date:           serviceDate,
			Rating:         payload.Rating,
			CommentPresent: payload.CommentPresent,
		}); err != nil {
			return err
		}

		return repository.AppendRecentActivity(ctx, RecentActivityRecord{
			ActivityType:   "feedback_submitted",
			OrganizationID: restaurantContext.OrganizationID,
			RestaurantID:   payload.RestaurantID,
			EntityID:       payload.FeedbackID,
			Title:          fmt.Sprintf("New %d-star feedback", payload.Rating),
			DetailsJSON: buildRecentActivityDetailsJSON(
				"orderId", payload.OrderID,
				"rating", payload.Rating,
				"commentPresent", payload.CommentPresent,
			),
			OccurredAt: submittedAt.UTC(),
		})
	}
}

func (factory *ProjectionEventHandlerFactory) resolveRestaurantContext(ctx context.Context, organizationID string, restaurantID string, restaurantName string, serviceMode string) (RestaurantAnalyticsContext, error) {
	orderFactory := NewOrderEventHandlerFactory(factory.restaurantReader, nil)
	return orderFactory.resolveRestaurantContext(ctx, organizationID, restaurantID, restaurantName, serviceMode)
}

func decodeRestaurantLifecycleAnalyticsPayload(raw json.RawMessage) (RestaurantLifecycleAnalyticsPayload, error) {
	var payload RestaurantLifecycleAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return RestaurantLifecycleAnalyticsPayload{}, fmt.Errorf("decode restaurant lifecycle analytics payload: %w", err)
	}
	if strings.TrimSpace(payload.OrganizationID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return RestaurantLifecycleAnalyticsPayload{}, fmt.Errorf("restaurant lifecycle analytics payload missing organizationId or restaurantId")
	}
	return payload, nil
}

func decodeStaffLifecycleAnalyticsPayload(raw json.RawMessage) (StaffLifecycleAnalyticsPayload, error) {
	var payload StaffLifecycleAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return StaffLifecycleAnalyticsPayload{}, fmt.Errorf("decode staff lifecycle analytics payload: %w", err)
	}
	if strings.TrimSpace(payload.OrganizationID) == "" || strings.TrimSpace(payload.RestaurantID) == "" || strings.TrimSpace(payload.StaffAssignmentID) == "" {
		return StaffLifecycleAnalyticsPayload{}, fmt.Errorf("staff lifecycle analytics payload missing identifiers")
	}
	return payload, nil
}

func decodeMenuItemLifecycleAnalyticsPayload(raw json.RawMessage) (MenuItemLifecycleAnalyticsPayload, error) {
	var payload MenuItemLifecycleAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return MenuItemLifecycleAnalyticsPayload{}, fmt.Errorf("decode menu item lifecycle analytics payload: %w", err)
	}
	if strings.TrimSpace(payload.MenuItemID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return MenuItemLifecycleAnalyticsPayload{}, fmt.Errorf("menu item lifecycle analytics payload missing identifiers")
	}
	return payload, nil
}

func decodeCategoryLifecycleAnalyticsPayload(raw json.RawMessage) (CategoryLifecycleAnalyticsPayload, error) {
	var payload CategoryLifecycleAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return CategoryLifecycleAnalyticsPayload{}, fmt.Errorf("decode category lifecycle analytics payload: %w", err)
	}
	if strings.TrimSpace(payload.RestaurantID) == "" || strings.TrimSpace(payload.CategoryID) == "" {
		return CategoryLifecycleAnalyticsPayload{}, fmt.Errorf("category lifecycle analytics payload missing identifiers")
	}
	return payload, nil
}

func decodeExtraLifecycleAnalyticsPayload(raw json.RawMessage) (ExtraLifecycleAnalyticsPayload, error) {
	var payload ExtraLifecycleAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ExtraLifecycleAnalyticsPayload{}, fmt.Errorf("decode extra lifecycle analytics payload: %w", err)
	}
	if strings.TrimSpace(payload.RestaurantID) == "" || strings.TrimSpace(payload.ExtraID) == "" {
		return ExtraLifecycleAnalyticsPayload{}, fmt.Errorf("extra lifecycle analytics payload missing identifiers")
	}
	return payload, nil
}

func decodeFeedbackSubmittedAnalyticsPayload(raw json.RawMessage) (FeedbackSubmittedAnalyticsPayload, error) {
	var payload FeedbackSubmittedAnalyticsPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return FeedbackSubmittedAnalyticsPayload{}, fmt.Errorf("decode feedback.submitted analytics payload: %w", err)
	}
	if strings.TrimSpace(payload.FeedbackID) == "" || strings.TrimSpace(payload.RestaurantID) == "" {
		return FeedbackSubmittedAnalyticsPayload{}, fmt.Errorf("feedback.submitted analytics payload missing identifiers")
	}
	return payload, nil
}
