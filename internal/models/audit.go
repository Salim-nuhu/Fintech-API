package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AuditLog struct {
	ID            primitive.ObjectID `bson:"_id,omitempty"   json:"id"`
	ClerkUserID   string             `bson:"clerk_user_id"   json:"clerk_user_id"`
	Action        string             `bson:"action"          json:"action"`
	Amount        float64            `bson:"amount"          json:"amount"`
	BalanceBefore float64            `bson:"balance_before"  json:"balance_before"`
	BalanceAfter  float64            `bson:"balance_after"   json:"balance_after"`
	IPAddress     string             `bson:"ip_address"      json:"ip_address"`
	CreatedAt     time.Time          `bson:"created_at"      json:"created_at"`
}