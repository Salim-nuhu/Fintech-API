package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"salim/internal/repository"
)

func RequireRole(walletRepo *repository.WalletRepo, roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetString("clerk_user_id")
		wallet, err := walletRepo.GetByClerkID(c.Request.Context(), userID)
		if err != nil || wallet == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "wallet not found"})
			return
		}
		for _, role := range roles {
			if wallet.Role == role {
				c.Set("wallet_role", wallet.Role)
				c.Next()
				return
			}
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error":    "access denied",
			"required": roles,
			"your_role": wallet.Role,
		})
	}
}