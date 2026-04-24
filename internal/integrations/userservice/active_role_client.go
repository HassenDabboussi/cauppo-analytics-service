package userservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cauppo/analytics-service/internal/middleware"
)

const (
	activeRoleIntrospectPath = "/internal/v1/auth/active-role/introspect"
	internalCallerHeader     = "X-Cauppo-Internal-Service"
	internalCallerValue      = "analytics-service"
)

type ActiveRoleIntrospectionClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewActiveRoleIntrospectionClient(baseURL string) (*ActiveRoleIntrospectionClient, error) {
	trimmedBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBaseURL == "" {
		return nil, errors.New("user-service internal URL is required")
	}

	if _, err := url.ParseRequestURI(trimmedBaseURL); err != nil {
		return nil, fmt.Errorf("parse user-service internal URL: %w", err)
	}

	return &ActiveRoleIntrospectionClient{
		baseURL: trimmedBaseURL,
		httpClient: &http.Client{
			Timeout: 2 * time.Second,
		},
	}, nil
}

func (client *ActiveRoleIntrospectionClient) Introspect(ctx context.Context, claims middleware.AuthClaims, activeRoleSessionRef string) (middleware.ActiveRoleSession, error) {
	if strings.TrimSpace(claims.Issuer) == "" || strings.TrimSpace(claims.UserID) == "" || strings.TrimSpace(claims.ZitadelSessionID) == "" || strings.TrimSpace(claims.ClientID) == "" {
		return middleware.ActiveRoleSession{}, errors.New("missing verified bearer tuple for active-role introspection")
	}

	body, err := json.Marshal(struct {
		Issuer           string `json:"issuer"`
		Subject          string `json:"subject"`
		ZitadelSessionID string `json:"zitadelSessionId"`
		ClientID         string `json:"clientId"`
	}{
		Issuer:           claims.Issuer,
		Subject:          claims.UserID,
		ZitadelSessionID: claims.ZitadelSessionID,
		ClientID:         claims.ClientID,
	})
	if err != nil {
		return middleware.ActiveRoleSession{}, fmt.Errorf("marshal active-role introspection request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.baseURL+activeRoleIntrospectPath, bytes.NewReader(body))
	if err != nil {
		return middleware.ActiveRoleSession{}, fmt.Errorf("create active-role introspection request: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(middleware.ActiveRoleHeaderName, strings.TrimSpace(activeRoleSessionRef))
	request.Header.Set(internalCallerHeader, internalCallerValue)

	response, err := client.httpClient.Do(request)
	if err != nil {
		return middleware.ActiveRoleSession{}, fmt.Errorf("call active-role introspection: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		if response.StatusCode == http.StatusForbidden {
			return middleware.ActiveRoleSession{}, fmt.Errorf("%w: %s", middleware.ErrActiveRoleMismatch, strings.TrimSpace(string(body)))
		}
		return middleware.ActiveRoleSession{}, fmt.Errorf("active-role introspection rejected with status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload struct {
		ActiveRoleSessionRef string    `json:"activeRoleSessionRef"`
		RoleID               string    `json:"roleId"`
		Role                 string    `json:"role"`
		ContextID            string    `json:"contextId"`
		ContextType          string    `json:"contextType"`
		ContextName          string    `json:"contextName"`
		SessionVersion       int       `json:"sessionVersion"`
		IdleExpiresAt        time.Time `json:"idleExpiresAt"`
		AbsoluteExpiresAt    time.Time `json:"absoluteExpiresAt"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return middleware.ActiveRoleSession{}, fmt.Errorf("decode active-role introspection response: %w", err)
	}

	return middleware.ActiveRoleSession{
		ActiveRoleSessionRef: payload.ActiveRoleSessionRef,
		RoleID:               payload.RoleID,
		Role:                 payload.Role,
		ContextID:            payload.ContextID,
		ContextType:          payload.ContextType,
		ContextName:          payload.ContextName,
		SessionVersion:       payload.SessionVersion,
		IdleExpiresAt:        payload.IdleExpiresAt,
		AbsoluteExpiresAt:    payload.AbsoluteExpiresAt,
	}, nil
}
