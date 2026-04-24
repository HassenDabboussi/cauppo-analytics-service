package middleware

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	ContextKeyClaims         = "auth.claims"
	ContextKeyUserID         = "auth.userId"
	ContextKeyRole           = "auth.role"
	ContextKeyRestaurantID   = "auth.restaurantId"
	ContextKeyOrganizationID = "auth.organizationId"
	RoleManager              = "MANAGER"
	RoleOwner                = "OWNER"
)

type TokenVerifier interface {
	Verify(ctx context.Context, token string) (AuthClaims, error)
}

type AuthClaims struct {
	UserID           string `json:"userId"`
	Role             string `json:"role"`
	RestaurantID     string `json:"restaurantId"`
	OrganizationID   string `json:"organizationId"`
	ContextType      string `json:"contextType"`
	ContextID        string `json:"contextId"`
	ZitadelSessionID string `json:"sid"`
	ClientID         string `json:"client_id"`
	AuthorizedParty  string `json:"azp"`
	jwt.RegisteredClaims
}

type ZitadelVerifier struct {
	verifier *oidc.IDTokenVerifier
}

func NewZitadelVerifier(ctx context.Context, issuerURL string, audience string, jwksURI string) (*ZitadelVerifier, error) {
	if strings.TrimSpace(issuerURL) == "" {
		return nil, errors.New("issuer URL is required")
	}

	if strings.TrimSpace(audience) == "" {
		return nil, errors.New("audience is required")
	}

	config := &oidc.Config{ClientID: audience}
	var verifier *oidc.IDTokenVerifier

	if strings.TrimSpace(jwksURI) != "" {
		verifier = oidc.NewVerifier(issuerURL, oidc.NewRemoteKeySet(ctx, jwksURI), config)
	} else {
		provider, err := oidc.NewProvider(ctx, issuerURL)
		if err != nil {
			return nil, fmt.Errorf("discover OIDC provider: %w", err)
		}

		verifier = provider.Verifier(config)
	}

	return &ZitadelVerifier{verifier: verifier}, nil
}

func (verifier *ZitadelVerifier) Verify(ctx context.Context, token string) (AuthClaims, error) {
	idToken, err := verifier.verifier.Verify(ctx, token)
	if err != nil {
		return AuthClaims{}, err
	}

	var claims AuthClaims
	if err := idToken.Claims(&claims); err != nil {
		return AuthClaims{}, fmt.Errorf("decode claims: %w", err)
	}

	claims.normalize()
	if err := claims.validateRequired(); err != nil {
		return AuthClaims{}, err
	}

	if err := claims.validateNotBefore(time.Now().UTC()); err != nil {
		return AuthClaims{}, err
	}

	return claims, nil
}

func JWTAuth(verifier TokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing bearer token")
			return
		}

		if verifier == nil {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid bearer token")
			return
		}

		claims, err := verifier.Verify(c.Request.Context(), token)
		if err != nil {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "invalid bearer token")
			return
		}

		SetClaimsContext(c, claims)

		c.Next()
	}
}

func SetClaimsContext(c *gin.Context, claims AuthClaims) {
	c.Set(ContextKeyClaims, claims)
	c.Set(ContextKeyUserID, claims.UserID)
	c.Set(ContextKeyRole, claims.Role)
	if claims.RestaurantID != "" {
		c.Set(ContextKeyRestaurantID, claims.RestaurantID)
	}
	if claims.OrganizationID != "" {
		c.Set(ContextKeyOrganizationID, claims.OrganizationID)
	}
}

func RequireRole(role string) gin.HandlerFunc {
	requiredRole := strings.ToUpper(strings.TrimSpace(role))

	return func(c *gin.Context) {
		claims, ok := ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, 401, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		if claims.Role != requiredRole {
			apihttp.WriteError(c, 403, "FORBIDDEN", fmt.Sprintf("required %s role", requiredRole))
			return
		}

		switch requiredRole {
		case RoleManager:
			if strings.TrimSpace(claims.RestaurantID) == "" {
				apihttp.WriteError(c, 403, "FORBIDDEN", "missing restaurant scope")
				return
			}
		case RoleOwner:
			if strings.TrimSpace(claims.OrganizationID) == "" {
				apihttp.WriteError(c, 403, "FORBIDDEN", "missing organization scope")
				return
			}
		}

		c.Next()
	}
}

func ClaimsFromContext(c *gin.Context) (AuthClaims, bool) {
	claimsValue, ok := c.Get(ContextKeyClaims)
	if !ok {
		return AuthClaims{}, false
	}

	claims, ok := claimsValue.(AuthClaims)
	if !ok {
		return AuthClaims{}, false
	}

	return claims, true
}

func (claims *AuthClaims) normalize() {
	claims.UserID = firstNonEmpty(claims.UserID, claims.Subject)
	claims.Role = strings.ToUpper(strings.TrimSpace(claims.Role))
	claims.ContextType = strings.ToUpper(strings.TrimSpace(claims.ContextType))
	claims.ZitadelSessionID = strings.TrimSpace(claims.ZitadelSessionID)
	claims.ClientID = firstNonEmpty(claims.ClientID, claims.AuthorizedParty)

	if claims.Role == RoleManager {
		claims.RestaurantID = firstNonEmpty(claims.RestaurantID, claims.ContextID)
	}

	if claims.Role == RoleOwner {
		claims.OrganizationID = firstNonEmpty(claims.OrganizationID, claims.ContextID)
	}
}

func (claims AuthClaims) validateRequired() error {
	if strings.TrimSpace(claims.UserID) == "" {
		return errors.New("missing subject claim")
	}

	if strings.TrimSpace(claims.Role) == "" {
		return errors.New("missing role claim")
	}

	return nil
}

func (claims AuthClaims) validateNotBefore(now time.Time) error {
	if claims.NotBefore != nil && now.Before(claims.NotBefore.Time) {
		return errors.New("token not yet valid")
	}

	return nil
}

func bearerToken(authorization string) (string, bool) {
	parts := strings.Fields(strings.TrimSpace(authorization))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}

	return parts[1], true
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}

	return ""
}
