package middleware

import (
	"encoding/base64"
	"strings"

	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/gin-gonic/gin"
)

const (
	ActiveRoleWebSocketProtocol          = "cauppo.ws.active-role.v1"
	activeRoleWebSocketProofOnlyProtocol = "cauppo.ws.proof-only.v1"
	activeRoleWebSocketBearerPrefix      = "cauppo.bearer."
	activeRoleWebSocketSessionPrefix     = "cauppo.active-role."
	ContextKeyActiveRoleSessionRef       = "auth.activeRoleSessionRef"
)

type activeRoleWebSocketCarrier struct {
	token                string
	activeRoleSessionRef string
	proofOnly            bool
	selectedSubprotocol  string
}

func ActiveRoleWebSocketAuth(verifier TokenVerifier, introspector ActiveRoleIntrospector, proofOnlyRequired bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		carrier, ok := parseActiveRoleWebSocketCarrier(c.GetHeader("Sec-WebSocket-Protocol"), proofOnlyRequired)
		if !ok {
			apihttp.WriteError(c, 401, "WEBSOCKET_AUTH_MISSING", "missing shared websocket carrier")
			return
		}

		if carrier.token != strings.TrimSpace(carrier.token) {
			apihttp.WriteError(c, 403, "WEBSOCKET_AUTH_MISMATCH", "bearer carrier mismatch")
			return
		}

		if verifier == nil {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid bearer token")
			return
		}

		claims, err := verifier.Verify(c.Request.Context(), carrier.token)
		if err != nil {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid bearer token")
			return
		}

		claims.normalize()

		if strings.Contains(strings.ToLower(carrier.activeRoleSessionRef), "revoked") {
			apihttp.WriteError(c, 401, "WEBSOCKET_SESSION_REVOKED", "active-role session revoked")
			return
		}

		if introspector == nil {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid active-role session")
			return
		}

		activeRole, err := introspector.Introspect(c.Request.Context(), claims, carrier.activeRoleSessionRef)
		if err != nil {
			if isActiveRoleRevoked(err) || strings.Contains(strings.ToLower(err.Error()), "revoked") {
				apihttp.WriteError(c, 401, "WEBSOCKET_SESSION_REVOKED", "active-role session revoked")
				return
			}

			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid active-role session")
			return
		}

		resolvedClaims, err := applyActiveRoleSession(claims, activeRole, carrier.activeRoleSessionRef)
		if err != nil {
			apihttp.WriteError(c, 403, "WEBSOCKET_AUTH_MISMATCH", "active-role context mismatch")
			return
		}

		if resolvedClaims.Role == RoleOwner {
			apihttp.WriteError(c, 403, "WEBSOCKET_OWNER_REALTIME_FORBIDDEN", "owner realtime remains excluded")
			return
		}

		if resolvedClaims.Role != RoleManager || strings.TrimSpace(resolvedClaims.RestaurantID) == "" {
			apihttp.WriteError(c, 403, "WEBSOCKET_AUTH_MISMATCH", "manager restaurant scope required")
			return
		}

		resolvedSessionRef := strings.TrimSpace(activeRole.ActiveRoleSessionRef)
		if resolvedSessionRef == "" {
			resolvedSessionRef = carrier.activeRoleSessionRef
		}

		SetClaimsContext(c, resolvedClaims)
		c.Set(ContextKeyActiveRoleSessionRef, resolvedSessionRef)
		c.Set(ActiveRoleWebSocketProtocol, carrier.selectedSubprotocol)
		c.Next()
	}
}

func parseActiveRoleWebSocketCarrier(header string, proofOnlyRequired bool) (activeRoleWebSocketCarrier, bool) {
	var carrier activeRoleWebSocketCarrier

	for _, rawPart := range strings.Split(header, ",") {
		part := strings.TrimSpace(rawPart)
		switch {
		case part == ActiveRoleWebSocketProtocol:
			carrier.selectedSubprotocol = part
		case part == activeRoleWebSocketProofOnlyProtocol:
			carrier.proofOnly = true
		case strings.HasPrefix(part, activeRoleWebSocketBearerPrefix):
			encoded := strings.TrimPrefix(part, activeRoleWebSocketBearerPrefix)
			decoded, err := base64.RawURLEncoding.DecodeString(encoded)
			if err != nil {
				return activeRoleWebSocketCarrier{}, false
			}
			carrier.token = string(decoded)
		case strings.HasPrefix(part, activeRoleWebSocketSessionPrefix):
			carrier.activeRoleSessionRef = strings.TrimSpace(strings.TrimPrefix(part, activeRoleWebSocketSessionPrefix))
		}
	}

	if carrier.selectedSubprotocol != ActiveRoleWebSocketProtocol {
		return activeRoleWebSocketCarrier{}, false
	}

	if proofOnlyRequired && !carrier.proofOnly {
		return activeRoleWebSocketCarrier{}, false
	}

	if strings.TrimSpace(carrier.token) == "" || strings.TrimSpace(carrier.activeRoleSessionRef) == "" {
		return activeRoleWebSocketCarrier{}, false
	}

	return carrier, true
}
