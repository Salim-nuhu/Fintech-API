// @title           Wallet API
// @version         1.0
// @description     A secure digital wallet API built with Go, MongoDB and Clerk authentication.
// @description     This API allows users to create wallets, deposit funds, withdraw funds,
// @description     transfer money between users and view their full transaction history.
// @description     All endpoints are protected with Clerk JWT authentication.
// @description
// @description     ## Authentication
// @description     All wallet endpoints require a valid Clerk JWT token in the Authorization header.
// @description     Format: `Bearer <your_jwt_token>`
// @description
// @description     ## Idempotency
// @description     All write operations (credit, debit, transfer) require an idempotency_key.
// @description     This prevents duplicate transactions if a request is retried.
// @description     Use a unique string per transaction e.g. "credit-ahmed-001"
// @description
// @description     ## Error Codes
// @description     - 400 Bad Request — missing or invalid fields
// @description     - 401 Unauthorized — missing or invalid JWT token
// @description     - 404 Not Found — wallet does not exist
// @description     - 409 Conflict — wallet already exists
// @description     - 422 Unprocessable Entity — insufficient balance
// @description     - 500 Internal Server Error — server or database error

// @contact.name   Ahmed Salim Nuhu
// @contact.email  ahmedsalimnuhu@gmail.com

// @license.name  MIT
// @license.url   https://opensource.org/licenses/MIT

// @host      localhost:8080
// @BasePath  /

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter your Clerk JWT token as: Bearer eyJhbGci...

package main

import (
	"context"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"salim/internal/config"
	"salim/internal/handlers"
	"salim/internal/repository"
	"salim/routes"
	_ "salim/docs"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		log.Fatal("Failed to connect to MongoDB:", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		log.Fatal("MongoDB ping failed:", err)
	}
	log.Println("Connected to MongoDB successfully")

	db := client.Database(cfg.MongoDB)

	// Wire the dependency chain
walletRepo := repository.NewWalletRepo(db)
txRepo     := repository.NewTransactionRepo(db)
walletH    := handlers.NewWalletHandler(walletRepo, txRepo)

r := routes.Setup(walletH, walletRepo, cfg.ClerkSecretKey)
	log.Println("Server starting on port", cfg.Port)
	r.Run(":" + cfg.Port)
}