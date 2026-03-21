package middleware

import "github.com/gin-gonic/gin"

// JWTAuth is a placeholder for scaffolded Zitadel JWT validation middleware.
func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
	}
}
