package routes

import (
	"log"
	"time"

	"salim/internal/handlers"
	"salim/internal/middleware"
	"salim/internal/repository"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func Setup(walletH *handlers.WalletHandler, walletRepo *repository.WalletRepo, clerkSecretKey string) *gin.Engine {
	if clerkSecretKey == "" {
		log.Fatal("CLERK_SECRET_KEY is empty")
	}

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
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// All wallet routes — any authenticated user
	wallet := r.Group("/wallet")
	wallet.Use(middleware.ClerkAuth(clerkSecretKey))
	{
		wallet.POST("/create",      walletH.CreateWallet)
		wallet.GET("/balance",      walletH.GetBalance)
		wallet.POST("/debit",       walletH.Debit)
		wallet.POST("/transfer",    walletH.Transfer)
		wallet.GET("/transactions", walletH.GetTransactions)
	}

	// Merchant only routes
	merchant := r.Group("/merchant")
	merchant.Use(middleware.ClerkAuth(clerkSecretKey))
	merchant.Use(middleware.RequireRole(walletRepo, "merchant", "admin"))
	{
		merchant.POST("/topup", walletH.MerchantTopUp)
	}

	// Admin only routes
	admin := r.Group("/admin")
	admin.Use(middleware.ClerkAuth(clerkSecretKey))
	admin.Use(middleware.RequireRole(walletRepo, "admin"))
	{
		admin.POST("/credit",  walletH.AdminCredit)
		admin.GET("/wallets",  walletH.AdminGetAllWallets)
		wallet.GET("/lookup/:account", walletH.LookupAccount)
	}

	return r
}