package routes

import (
	"log"
	"time"

	"salim/internal/handlers"
	"salim/internal/middleware"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func Setup(walletH *handlers.WalletHandler, clerkSecretKey string) *gin.Engine {
	if clerkSecretKey == "" {
		log.Fatal("CLERK_SECRET_KEY is empty")
	}
	log.Printf("Setup: Initializing with Clerk Secret Key starting with: %s...", clerkSecretKey[:8])
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	r.Static("/static", "./static")

	// Swagger UI route
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	wallet := r.Group("/wallet")
	wallet.Use(middleware.ClerkAuth(clerkSecretKey))
	{
		wallet.POST("/create", walletH.CreateWallet)
		wallet.GET("/balance", walletH.GetBalance)
		wallet.POST("/credit", walletH.Credit)
		wallet.POST("/debit", walletH.Debit)
		wallet.POST("/transfer", walletH.Transfer)
		wallet.GET("/transactions", walletH.GetTransactions)
	}

	return r
}
