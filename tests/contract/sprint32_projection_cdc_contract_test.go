package contract_test

import (
	"encoding/json"
	"testing"
)

type restaurantLifecycleEvent struct {
	EventType string `json:"eventType"`
	Tenant    struct {
		OrganizationID string `json:"organizationId"`
		RestaurantID   string `json:"restaurantId"`
	} `json:"tenant"`
	Payload struct {
		OrganizationID string `json:"organizationId"`
		RestaurantID   string `json:"restaurantId"`
		Name           string `json:"name"`
		Timezone       string `json:"timezone"`
		ServiceMode    string `json:"serviceMode"`
		IsActive       bool   `json:"isActive"`
	} `json:"payload"`
}

type staffLifecycleEvent struct {
	EventType string `json:"eventType"`
	Tenant    struct {
		OrganizationID string `json:"organizationId"`
		RestaurantID   string `json:"restaurantId"`
	} `json:"tenant"`
	Payload struct {
		OrganizationID    string `json:"organizationId"`
		RestaurantID      string `json:"restaurantId"`
		StaffAssignmentID string `json:"staffAssignmentId"`
		UserID            string `json:"userId"`
		FullName          string `json:"fullName"`
		Role              string `json:"role"`
		EmploymentStatus  string `json:"employmentStatus"`
		IsActive          bool   `json:"isActive"`
	} `json:"payload"`
}

type menuItemLifecycleEvent struct {
	EventType string `json:"eventType"`
	Tenant    struct {
		RestaurantID string `json:"restaurantId"`
	} `json:"tenant"`
	Payload struct {
		MenuItemID    string   `json:"menuItemId"`
		RestaurantID  string   `json:"restaurantId"`
		CategoryID    string   `json:"categoryId"`
		CategoryName  string   `json:"categoryName"`
		Name          string   `json:"name"`
		Price         float64  `json:"price"`
		ExtraIDs      []string `json:"extraIds"`
		IsActive      bool     `json:"isActive"`
		UpdatedFields []string `json:"updatedFields"`
	} `json:"payload"`
}

type feedbackSubmittedEvent struct {
	EventType string `json:"eventType"`
	Tenant    struct {
		OrganizationID string `json:"organizationId"`
		RestaurantID   string `json:"restaurantId"`
	} `json:"tenant"`
	Payload struct {
		FeedbackID     string `json:"feedbackId"`
		OrganizationID string `json:"organizationId"`
		RestaurantID   string `json:"restaurantId"`
		CustomerID     string `json:"customerId"`
		OrderID        string `json:"orderId"`
		Rating         int    `json:"rating"`
		CommentPresent bool   `json:"commentPresent"`
		SubmittedAt    string `json:"submittedAt"`
	} `json:"payload"`
}

type restaurantBatchSnapshotResponse struct {
	Restaurants []struct {
		RestaurantID   string `json:"restaurantId"`
		OrganizationID string `json:"organizationId"`
		Name           string `json:"name"`
		Timezone       string `json:"timezone"`
		ServiceMode    string `json:"serviceMode"`
		IsActive       bool   `json:"isActive"`
	} `json:"restaurants"`
}

type staffBatchSnapshotResponse struct {
	StaffAssignments []struct {
		OrganizationID    string `json:"organizationId"`
		RestaurantID      string `json:"restaurantId"`
		StaffAssignmentID string `json:"staffAssignmentId"`
		UserID            string `json:"userId"`
		FullName          string `json:"fullName"`
		Role              string `json:"role"`
		EmploymentStatus  string `json:"employmentStatus"`
		IsActive          bool   `json:"isActive"`
	} `json:"staffAssignments"`
}

type catalogSnapshotResponse struct {
	RestaurantID string `json:"restaurantId"`
	MenuID       string `json:"menuId"`
	Categories   []struct {
		CategoryID string `json:"categoryId"`
		Name       string `json:"name"`
		IsActive   bool   `json:"isActive"`
	} `json:"categories"`
	Items []struct {
		MenuItemID   string   `json:"menuItemId"`
		CategoryID   string   `json:"categoryId"`
		CategoryName string   `json:"categoryName"`
		Name         string   `json:"name"`
		Price        float64  `json:"price"`
		ExtraIDs     []string `json:"extraIds"`
		IsActive     bool     `json:"isActive"`
	} `json:"items"`
	Extras []struct {
		ExtraID  string  `json:"extraId"`
		Name     string  `json:"name"`
		Price    float64 `json:"price"`
		IsActive bool    `json:"isActive"`
	} `json:"extras"`
}

func TestSprint32ProjectionCDCContracts(t *testing.T) {
	t.Run("analytics can decode projection producer events", func(t *testing.T) {
		t.Run("restaurant lifecycle envelope remains analytics-complete", func(t *testing.T) {
			raw := []byte(`{"eventType":"restaurant.updated","tenant":{"organizationId":"org-test-001","restaurantId":"rest-test-001"},"payload":{"organizationId":"org-test-001","restaurantId":"rest-test-001","name":"Test Restaurant","timezone":"Africa/Tunis","serviceMode":"WAITER","isActive":true}}`)

			var event restaurantLifecycleEvent
			mustDecodeContractJSON(t, raw, &event)

			if event.Payload.OrganizationID == "" || event.Payload.RestaurantID == "" || event.Payload.Timezone == "" {
				t.Fatalf("expected complete restaurant snapshot, got %#v", event)
			}
		})

		t.Run("staff lifecycle envelope remains analytics-complete", func(t *testing.T) {
			raw := []byte(`{"eventType":"staff.updated","tenant":{"organizationId":"org-test-001","restaurantId":"rest-test-001"},"payload":{"organizationId":"org-test-001","restaurantId":"rest-test-001","staffAssignmentId":"role-010","userId":"550e8400-e29b-41d4-a716-446655440010","fullName":"Sami Trabelsi","role":"WAITER","employmentStatus":"ACTIVE","isActive":true}}`)

			var event staffLifecycleEvent
			mustDecodeContractJSON(t, raw, &event)

			if event.Payload.StaffAssignmentID == "" || event.Payload.UserID == "" || event.Payload.EmploymentStatus == "" {
				t.Fatalf("expected complete staff snapshot, got %#v", event)
			}
		})

		t.Run("menu item lifecycle envelope remains analytics-complete", func(t *testing.T) {
			raw := []byte(`{"eventType":"menu_item.updated","tenant":{"restaurantId":"rest-test-001"},"payload":{"menuItemId":"item-001","restaurantId":"rest-test-001","categoryId":"cat-001","categoryName":"Appetizers","name":"Spring Rolls","price":7.5,"extraIds":["extra-001","extra-003"],"isActive":true,"updatedFields":["name","price"]}}`)

			var event menuItemLifecycleEvent
			mustDecodeContractJSON(t, raw, &event)

			if event.Payload.MenuItemID == "" || event.Payload.CategoryName == "" || len(event.Payload.ExtraIDs) == 0 {
				t.Fatalf("expected complete menu item snapshot, got %#v", event)
			}
		})

		t.Run("feedback envelope remains analytics-complete", func(t *testing.T) {
			raw := []byte(`{"eventType":"feedback.submitted","tenant":{"organizationId":"org-test-001","restaurantId":"rest-test-001"},"payload":{"feedbackId":"fb-001","organizationId":"org-test-001","restaurantId":"rest-test-001","customerId":"cust-001","orderId":"ord-001","rating":5,"commentPresent":true,"submittedAt":"2026-05-17T12:45:00Z"}}`)

			var event feedbackSubmittedEvent
			mustDecodeContractJSON(t, raw, &event)

			if event.Payload.FeedbackID == "" || event.Payload.OrganizationID == "" || event.Payload.SubmittedAt == "" {
				t.Fatalf("expected complete feedback snapshot, got %#v", event)
			}
		})
	})

	t.Run("analytics can decode repair snapshot responses", func(t *testing.T) {
		t.Run("restaurant batch snapshot remains rebuild-safe", func(t *testing.T) {
			raw := []byte(`{"restaurants":[{"restaurantId":"rest-test-001","organizationId":"org-test-001","name":"Test Restaurant","timezone":"Africa/Tunis","serviceMode":"WAITER","isActive":true}]}`)

			var response restaurantBatchSnapshotResponse
			mustDecodeContractJSON(t, raw, &response)

			if len(response.Restaurants) != 1 || response.Restaurants[0].Timezone == "" {
				t.Fatalf("expected rebuild-safe restaurant snapshot, got %#v", response)
			}
		})

		t.Run("staff batch snapshot remains rebuild-safe", func(t *testing.T) {
			raw := []byte(`{"staffAssignments":[{"organizationId":"org-test-001","restaurantId":"rest-test-001","staffAssignmentId":"role-010","userId":"550e8400-e29b-41d4-a716-446655440010","fullName":"Sami Trabelsi","role":"WAITER","employmentStatus":"ACTIVE","isActive":true}]}`)

			var response staffBatchSnapshotResponse
			mustDecodeContractJSON(t, raw, &response)

			if len(response.StaffAssignments) != 1 || response.StaffAssignments[0].StaffAssignmentID == "" {
				t.Fatalf("expected rebuild-safe staff snapshot, got %#v", response)
			}
		})

		t.Run("catalog snapshot remains rebuild-safe", func(t *testing.T) {
			raw := []byte(`{"restaurantId":"rest-test-001","menuId":"menu-001","categories":[{"categoryId":"cat-001","name":"Appetizers","isActive":true}],"items":[{"menuItemId":"item-001","categoryId":"cat-001","categoryName":"Appetizers","name":"Spring Rolls","price":7.5,"extraIds":["extra-001"],"isActive":true}],"extras":[{"extraId":"extra-001","name":"Extra Cheese","price":1.25,"isActive":true}]}`)

			var response catalogSnapshotResponse
			mustDecodeContractJSON(t, raw, &response)

			if response.MenuID == "" || len(response.Items) != 1 || response.Items[0].CategoryName == "" {
				t.Fatalf("expected rebuild-safe catalog snapshot, got %#v", response)
			}
		})
	})
}

func mustDecodeContractJSON(t *testing.T, raw []byte, target any) {
	t.Helper()

	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("decode contract json: %v", err)
	}
}
