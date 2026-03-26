package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"salim/internal/models"
)

type TransactionRepo struct {
	collection         *mongo.Collection
	idempotencyCollection *mongo.Collection
}

func NewTransactionRepo(db *mongo.Database) *TransactionRepo {
	return &TransactionRepo{
		collection:            db.Collection("transactions"),
		idempotencyCollection: db.Collection("idempotency_keys"),
	}
}

// IsIdempotencyKeySeen checks if this exact request was already processed
func (r *TransactionRepo) IsIdempotencyKeySeen(ctx context.Context, key string) (*models.Transaction, error) {
	var tx models.Transaction
	err := r.idempotencyCollection.FindOne(ctx, bson.M{"key": key}).Decode(&tx)
	if err == mongo.ErrNoDocuments {
		return nil, nil // not seen before, safe to proceed
	}
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

// SaveTransaction writes a completed transaction and marks the idempotency key as used
func (r *TransactionRepo) SaveTransaction(ctx context.Context, tx *models.Transaction) error {
	tx.ID = primitive.NewObjectID()
	tx.CreatedAt = time.Now()

	// Save the transaction record
	_, err := r.collection.InsertOne(ctx, tx)
	if err != nil {
		return err
	}

	// Mark idempotency key as used so duplicate requests return early
	_, err = r.idempotencyCollection.InsertOne(ctx, bson.M{
		"key":        tx.IdempotencyKey,
		"created_at": time.Now(),
	})
	return err
}

// GetTransactions returns all transactions for a user, newest first
func (r *TransactionRepo) GetTransactions(ctx context.Context, clerkUserID string) ([]models.Transaction, error) {
	opts := options.Find().SetSort(bson.M{"created_at": -1})
	cursor, err := r.collection.Find(ctx, bson.M{"clerk_user_id": clerkUserID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var txs []models.Transaction
	if err := cursor.All(ctx, &txs); err != nil {
		return nil, err
	}
	return txs, nil
}