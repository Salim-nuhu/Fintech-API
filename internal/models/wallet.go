package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Wallet struct {
	ID            primitive.ObjectID `bson:"_id,omitempty"    json:"id"`
	ClerkUserID   string             `bson:"clerk_user_id"    json:"clerk_user_id"`
	Email         string             `bson:"email"            json:"email"`
	Balance       float64            `bson:"balance"          json:"balance"`
	Role          string             `bson:"role"             json:"role"`
	AccountNumber string             `bson:"account_number"   json:"account_number"`
	CreatedAt     time.Time          `bson:"created_at"       json:"created_at"`
	UpdatedAt     time.Time          `bson:"updated_at"       json:"updated_at"`
}