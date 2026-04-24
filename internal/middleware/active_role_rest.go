package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/gin-gonic/gin"
)

const ActiveRoleHeaderName = "X-Cauppo-Active-Role"

var ErrActiveRoleMismatch = errors.New("active-role context mismatch")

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

func ActiveRoleRESTAuth(introspector ActiveRoleIntrospector) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		activeRoleSessionRef := strings.TrimSpace(c.GetHeader(ActiveRoleHeaderName))
		if activeRoleSessionRef == "" {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing active-role session")
			return
		}

		if introspector == nil {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid active-role session")
			return
		}

		activeRole, err := introspector.Introspect(c.Request.Context(), claims, activeRoleSessionRef)
		if err != nil {
			if errors.Is(err, ErrActiveRoleMismatch) {
				apihttp.WriteError(c, http.StatusForbidden, "AUTH_MISMATCH", "active-role context mismatch")
				return
			}

			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid active-role session")
			return
		}

		resolvedClaims, err := applyActiveRoleSession(claims, activeRole, activeRoleSessionRef)
		if err != nil {
			apihttp.WriteError(c, http.StatusForbidden, "AUTH_MISMATCH", "active-role context mismatch")
			return
		}

		SetClaimsContext(c, resolvedClaims)
		c.Set(ContextKeyActiveRoleSessionRef, activeRole.ActiveRoleSessionRef)
		c.Next()
	}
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

	if claims.Role != "" && claims.Role != role {
		return AuthClaims{}, errors.New("active-role role mismatch")
	}

	if claims.ContextType != "" && claims.ContextType != contextType {
		return AuthClaims{}, errors.New("active-role context type mismatch")
	}

	if claims.ContextID != "" && claims.ContextID != contextID {
		return AuthClaims{}, errors.New("active-role context mismatch")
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
		if claims.RestaurantID != "" && claims.RestaurantID != contextID {
			return AuthClaims{}, errors.New("manager restaurant mismatch")
		}
		resolvedClaims.RestaurantID = contextID
	case RoleOwner:
		if contextType != "ORGANIZATION" || contextID == "" {
			return AuthClaims{}, errors.New("owner active-role scope mismatch")
		}
		if claims.OrganizationID != "" && claims.OrganizationID != contextID {
			return AuthClaims{}, errors.New("owner organization mismatch")
		}
		resolvedClaims.OrganizationID = contextID
	default:
		return AuthClaims{}, errors.New("unsupported active-role")
	}

	return resolvedClaims, nil
}
