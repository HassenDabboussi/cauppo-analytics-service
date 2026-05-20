package userservice

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProjectionRepairClient_BatchRestaurantSnapshots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != restaurantBatchSnapshotPath {
			t.Fatalf("path = %q, want %q", request.URL.Path, restaurantBatchSnapshotPath)
		}
		if request.Method != http.MethodPost {
			t.Fatalf("method = %q, want POST", request.Method)
		}
		if request.Header.Get(internalCallerHeader) != internalCallerValue {
			t.Fatalf("internal caller header = %q, want %q", request.Header.Get(internalCallerHeader), internalCallerValue)
		}

		var payload struct {
			RestaurantIDs []string `json:"restaurantIds"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if len(payload.RestaurantIDs) != 1 || payload.RestaurantIDs[0] != "rest-1" {
			t.Fatalf("restaurantIds = %#v, want [rest-1]", payload.RestaurantIDs)
		}

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"restaurants":[{"restaurantId":"rest-1","organizationId":"org-1","name":"Main","timezone":"Africa/Tunis","serviceMode":"WAITER","isActive":true}]}`))
	}))
	defer server.Close()

	client, err := NewProjectionRepairClient(server.URL)
	if err != nil {
		t.Fatalf("NewProjectionRepairClient returned error: %v", err)
	}

	restaurants, err := client.BatchRestaurantSnapshots(context.Background(), []string{"rest-1", "rest-1", " "})
	if err != nil {
		t.Fatalf("BatchRestaurantSnapshots returned error: %v", err)
	}
	if len(restaurants) != 1 {
		t.Fatalf("restaurants length = %d, want 1", len(restaurants))
	}
	if restaurants[0].Timezone != "Africa/Tunis" {
		t.Fatalf("timezone = %q, want %q", restaurants[0].Timezone, "Africa/Tunis")
	}
}

func TestProjectionRepairClient_BatchStaffSnapshots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != staffBatchSnapshotPath {
			t.Fatalf("path = %q, want %q", request.URL.Path, staffBatchSnapshotPath)
		}

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"staffAssignments":[{"staffAssignmentId":"staff-1","organizationId":"org-1","restaurantId":"rest-1","userId":"user-1","fullName":"Manager One","role":"MANAGER","employmentStatus":"ACTIVE","isActive":true}]}`))
	}))
	defer server.Close()

	client, err := NewProjectionRepairClient(server.URL)
	if err != nil {
		t.Fatalf("NewProjectionRepairClient returned error: %v", err)
	}

	assignments, err := client.BatchStaffSnapshots(context.Background(), []string{"rest-1"})
	if err != nil {
		t.Fatalf("BatchStaffSnapshots returned error: %v", err)
	}
	if len(assignments) != 1 {
		t.Fatalf("assignments length = %d, want 1", len(assignments))
	}
	if assignments[0].Role != "MANAGER" {
		t.Fatalf("role = %q, want %q", assignments[0].Role, "MANAGER")
	}
}
