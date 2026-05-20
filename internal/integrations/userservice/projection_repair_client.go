package userservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	restaurantBatchSnapshotPath = "/internal/v1/restaurants:batch-snapshot"
	staffBatchSnapshotPath      = "/internal/v1/restaurants/staff:batch-snapshot"
)

type RestaurantSnapshot struct {
	RestaurantID   string `json:"restaurantId"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Timezone       string `json:"timezone"`
	ServiceMode    string `json:"serviceMode"`
	IsActive       bool   `json:"isActive"`
}

type StaffAssignmentSnapshot struct {
	StaffAssignmentID string `json:"staffAssignmentId"`
	OrganizationID    string `json:"organizationId"`
	RestaurantID      string `json:"restaurantId"`
	UserID            string `json:"userId"`
	FullName          string `json:"fullName"`
	Role              string `json:"role"`
	EmploymentStatus  string `json:"employmentStatus"`
	IsActive          bool   `json:"isActive"`
}

type ProjectionRepairClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewProjectionRepairClient(baseURL string) (*ProjectionRepairClient, error) {
	trimmedBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBaseURL == "" {
		return nil, errors.New("user-service internal URL is required")
	}

	return &ProjectionRepairClient{
		baseURL: trimmedBaseURL,
		httpClient: &http.Client{
			Timeout: 3 * time.Second,
		},
	}, nil
}

func (client *ProjectionRepairClient) BatchRestaurantSnapshots(ctx context.Context, restaurantIDs []string) ([]RestaurantSnapshot, error) {
	var response struct {
		Restaurants []RestaurantSnapshot `json:"restaurants"`
	}

	if err := client.postBatchSnapshot(ctx, restaurantBatchSnapshotPath, restaurantIDs, &response); err != nil {
		return nil, err
	}

	return response.Restaurants, nil
}

func (client *ProjectionRepairClient) BatchStaffSnapshots(ctx context.Context, restaurantIDs []string) ([]StaffAssignmentSnapshot, error) {
	var response struct {
		StaffAssignments []StaffAssignmentSnapshot `json:"staffAssignments"`
	}

	if err := client.postBatchSnapshot(ctx, staffBatchSnapshotPath, restaurantIDs, &response); err != nil {
		return nil, err
	}

	return response.StaffAssignments, nil
}

func (client *ProjectionRepairClient) postBatchSnapshot(ctx context.Context, path string, restaurantIDs []string, destination any) error {
	if client == nil || client.httpClient == nil {
		return errors.New("projection repair client is not configured")
	}

	payload, err := json.Marshal(map[string]any{
		"restaurantIds": dedupeRestaurantIDs(restaurantIDs),
	})
	if err != nil {
		return fmt.Errorf("marshal projection repair payload: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create projection repair request: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(internalCallerHeader, internalCallerValue)
	request.Header.Set("X-Trace-Id", newInternalTraceID())

	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("call projection repair endpoint %s: %w", path, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("projection repair endpoint %s rejected with status %d: %s", path, response.StatusCode, strings.TrimSpace(string(body)))
	}

	if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
		return fmt.Errorf("decode projection repair response %s: %w", path, err)
	}

	return nil
}

func dedupeRestaurantIDs(restaurantIDs []string) []string {
	result := make([]string, 0, len(restaurantIDs))
	seen := make(map[string]struct{}, len(restaurantIDs))

	for _, restaurantID := range restaurantIDs {
		trimmed := strings.TrimSpace(restaurantID)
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

func newInternalTraceID() string {
	return fmt.Sprintf("analytics-repair-%d", time.Now().UTC().UnixNano())
}
