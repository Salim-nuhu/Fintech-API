package repository

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"salim/internal/models"
)
type WalletRepo struct {
	collection *mongo.Collection
}

func NewWalletRepo(db *mongo.Database) *WalletRepo {
	return &WalletRepo{
		collection: db.Collection("wallets"),
	}
}

// CreateWallet creates a new wallet for a user
func (r *WalletRepo) CreateWallet(ctx context.Context, clerkUserID, email string) (*models.Wallet, error) {
	wallet := &models.Wallet{
		ID:          primitive.NewObjectID(),
		ClerkUserID: clerkUserID,
		Email:       email,
		Balance:     0.00,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	_, err := r.collection.InsertOne(ctx, wallet)
	if err != nil {
		return nil, err
	}
	return wallet, nil
}

// GetByClerkID finds a wallet by Clerk user ID
func (r *WalletRepo) GetByClerkID(ctx context.Context, clerkUserID string) (*models.Wallet, error) {
	var wallet models.Wallet
	err := r.collection.FindOne(ctx, bson.M{"clerk_user_id": clerkUserID}).Decode(&wallet)
	if err == mongo.ErrNoDocuments {
		return nil, nil // wallet does not exist yet
	}
	if err != nil {
		return nil, err
	}
	return &wallet, nil
}

// Credit adds money to a wallet atomically
func (r *WalletRepo) Credit(ctx context.Context, clerkUserID string, amount float64) (*models.Wallet, error) {
	filter := bson.M{"clerk_user_id": clerkUserID}
	update := bson.M{
		"$inc": bson.M{"balance": amount},
		"$set": bson.M{"updated_at": time.Now()},
	}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var updated models.Wallet
	err := r.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Debit removes money from a wallet atomically — only if balance is sufficient
func (r *WalletRepo) Debit(ctx context.Context, clerkUserID string, amount float64) (*models.Wallet, error) {
	filter := bson.M{
		"clerk_user_id": clerkUserID,
		"balance":       bson.M{"$gte": amount}, // guard: only debit if enough balance
	}
	update := bson.M{
		"$inc": bson.M{"balance": -amount},
		"$set": bson.M{"updated_at": time.Now()},
	}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var updated models.Wallet
	err := r.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err == mongo.ErrNoDocuments {
		return nil, nil // means insufficient balance
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Transfer atomically debits sender and credits receiver in one MongoDB session
func (r *WalletRepo) Transfer(ctx context.Context, senderClerkID, receiverClerkID string, amount float64) (*models.Wallet, *models.Wallet, error) {
	// Start a MongoDB session
	session, err := r.collection.Database().Client().StartSession()
	if err != nil {
		return nil, nil, err
	}
	defer session.EndSession(ctx)

	// Run everything inside a transaction
	var senderWallet, receiverWallet models.Wallet

	_, err = session.WithTransaction(ctx, func(sessCtx mongo.SessionContext) (interface{}, error) {
		// 1. Debit sender — only if they have enough balance
		senderFilter := bson.M{
			"clerk_user_id": senderClerkID,
			"balance":       bson.M{"$gte": amount},
		}
		senderUpdate := bson.M{
			"$inc": bson.M{"balance": -amount},
			"$set": bson.M{"updated_at": time.Now()},
		}
		opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
		err := r.collection.FindOneAndUpdate(sessCtx, senderFilter, senderUpdate, opts).Decode(&senderWallet)
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("insufficient balance")
		}
		if err != nil {
			return nil, err
		}

		// 2. Credit receiver
		receiverFilter := bson.M{"clerk_user_id": receiverClerkID}
		receiverUpdate := bson.M{
			"$inc": bson.M{"balance": amount},
			"$set": bson.M{"updated_at": time.Now()},
		}
		err = r.collection.FindOneAndUpdate(sessCtx, receiverFilter, receiverUpdate, opts).Decode(&receiverWallet)
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("receiver wallet not found")
		}
		if err != nil {
			return nil, err
		}

		return nil, nil
	})

	if err != nil {
		return nil, nil, err
	}

	return &senderWallet, &receiverWallet, nil
}