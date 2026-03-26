package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type TransactionType string

const (
	TransactionCredit   TransactionType = "credit"
	TransactionDebit    TransactionType = "debit"
	TransactionTransfer TransactionType = "transfer"
)

type Transaction struct {
	ID              primitive.ObjectID `bson:"_id,omitempty"      json:"id"`
	ClerkUserID     string             `bson:"clerk_user_id"      json:"clerk_user_id"`
	Type            TransactionType    `bson:"type"               json:"type"`
	Amount          float64            `bson:"amount"             json:"amount"`
	BalanceBefore   float64            `bson:"balance_before"     json:"balance_before"`
	BalanceAfter    float64            `bson:"balance_after"      json:"balance_after"`
	CounterpartyID  string             `bson:"counterparty_id"    json:"counterparty_id,omitempty"`
	IdempotencyKey  string             `bson:"idempotency_key"    json:"idempotency_key"`
	CreatedAt       time.Time          `bson:"created_at"         json:"created_at"`
}