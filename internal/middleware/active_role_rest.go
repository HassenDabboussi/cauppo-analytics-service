package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/gin-gonic/gin"
)

const ActiveRoleHeaderName = "X-Cauppo-Active-Role"

var (
	ErrActiveRoleMismatch = errors.New("active-role context mismatch")
	ErrActiveRoleRevoked  = errors.New("active-role session revoked")
)

type ActiveRoleIntrospector interface {
	Introspect(ctx context.Context, claims AuthClaims, activeRoleSessionRef string) (ActiveRoleSession, error)
}

type ActiveRoleSession struct {
	ActiveRoleSessionRef string
	RoleID               string
	Role                 string
	ContextID            string
	ContextType          string
	ContextName          string
	SessionVersion       int
	IdleExpiresAt        time.Time
	AbsoluteExpiresAt    time.Time
}

func ActiveRoleRESTDualModeAuth(introspector ActiveRoleIntrospector) gin.HandlerFunc {
	return func(c *gin.Context) {
		if hasForgedInternalActorHeaders(c) {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid internal actor headers")
			return
		}

		claims, ok := ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		activeRoleSessionRef, ok := publicActiveRoleSessionRef(c)
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing active-role session")
			return
		}

		resolvedClaims, resolvedSessionRef, err := resolveActiveRoleClaims(c.Request.Context(), introspector, claims, activeRoleSessionRef)
		if err != nil {
			writeActiveRoleAuthError(c, err)
			return
		}

		SetClaimsContext(c, resolvedClaims)
		c.Set(ContextKeyActiveRoleSessionRef, resolvedSessionRef)
		c.Next()
	}
}

func ActiveRoleRESTAuth(introspector ActiveRoleIntrospector) gin.HandlerFunc {
	return func(c *gin.Context) {
		if hasForgedInternalActorHeaders(c) {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid internal actor headers")
			return
		}

		claims, ok := ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		activeRoleSessionRef, ok := publicActiveRoleSessionRef(c)
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing active-role session")
			return
		}

		resolvedClaims, resolvedSessionRef, err := resolveActiveRoleClaims(c.Request.Context(), introspector, claims, activeRoleSessionRef)
		if err != nil {
			writeActiveRoleAuthError(c, err)
			return
		}

		SetClaimsContext(c, resolvedClaims)
		c.Set(ContextKeyActiveRoleSessionRef, resolvedSessionRef)
		c.Next()
	}
}

func publicActiveRoleSessionRef(c *gin.Context) (string, bool) {
	rawSessionRef := c.GetHeader(ActiveRoleHeaderName)
	activeRoleSessionRef := strings.TrimSpace(rawSessionRef)
	if activeRoleSessionRef == "" || rawSessionRef != activeRoleSessionRef {
		return "", false
	}

	return activeRoleSessionRef, true
}

func hasForgedInternalActorHeaders(c *gin.Context) bool {
	for headerName := range c.Request.Header {
		if strings.HasPrefix(http.CanonicalHeaderKey(headerName), "X-Cauppo-Actor-") {
			return true
		}
	}

	return false
}

func resolveActiveRoleClaims(ctx context.Context, introspector ActiveRoleIntrospector, claims AuthClaims, activeRoleSessionRef string) (AuthClaims, string, error) {
	if introspector == nil {
		return AuthClaims{}, "", errors.New("invalid active-role session")
	}

	activeRole, err := introspector.Introspect(ctx, claims, activeRoleSessionRef)
	if err != nil {
		if errors.Is(err, ErrActiveRoleMismatch) {
			return AuthClaims{}, "", ErrActiveRoleMismatch
		}

		return AuthClaims{}, "", err
	}

	resolvedClaims, err := applyActiveRoleSession(claims, activeRole, activeRoleSessionRef)
	if err != nil {
		return AuthClaims{}, "", fmt.Errorf("%w: %v", ErrActiveRoleMismatch, err)
	}

	resolvedSessionRef := strings.TrimSpace(activeRole.ActiveRoleSessionRef)
	if resolvedSessionRef == "" {
		resolvedSessionRef = activeRoleSessionRef
	}

	return resolvedClaims, resolvedSessionRef, nil
}

func writeActiveRoleAuthError(c *gin.Context, err error) {
	if errors.Is(err, ErrActiveRoleMismatch) {
		apihttp.WriteError(c, http.StatusForbidden, "AUTH_MISMATCH", "active-role context mismatch")
		return
	}

	apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid active-role session")
}

func isActiveRoleRevoked(err error) bool {
	return errors.Is(err, ErrActiveRoleRevoked)
}

func applyActiveRoleSession(claims AuthClaims, session ActiveRoleSession, fallbackSessionRef string) (AuthClaims, error) {
	role := strings.ToUpper(strings.TrimSpace(session.Role))
	contextType := strings.ToUpper(strings.TrimSpace(session.ContextType))
	contextID := strings.TrimSpace(session.ContextID)
	activeRoleSessionRef := strings.TrimSpace(session.ActiveRoleSessionRef)
	if activeRoleSessionRef == "" {
		activeRoleSessionRef = fallbackSessionRef
	}

	if role == "" || activeRoleSessionRef == "" {
		return AuthClaims{}, errors.New("active-role session is incomplete")
	}

	resolvedClaims := claims
	resolvedClaims.Role = role
	resolvedClaims.ContextType = contextType
	resolvedClaims.ContextID = contextID
	resolvedClaims.RestaurantID = ""
	resolvedClaims.OrganizationID = ""

	switch role {
	case RoleManager:
		if contextType != "RESTAURANT" || contextID == "" {
			return AuthClaims{}, errors.New("manager active-role scope mismatch")
		}
		resolvedClaims.RestaurantID = contextID
	case RoleOwner:
		if contextType != "ORGANIZATION" || contextID == "" {
			return AuthClaims{}, errors.New("owner active-role scope mismatch")
		}
		resolvedClaims.OrganizationID = contextID
	default:
		return AuthClaims{}, errors.New("unsupported active-role")
	}

	return resolvedClaims, nil
}
