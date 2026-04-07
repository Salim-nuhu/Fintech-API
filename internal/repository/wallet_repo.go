package repository

import (
	"context"
	"fmt"
	"math/rand"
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

// generateAccountNumber creates a unique 5-digit account number
func (r *WalletRepo) generateAccountNumber(ctx context.Context) (string, error) {
	for attempts := 0; attempts < 10; attempts++ {
		number := fmt.Sprintf("%05d", rand.Intn(90000)+10000)
		count, err := r.collection.CountDocuments(ctx, bson.M{"account_number": number})
		if err != nil {
			return "", err
		}
		if count == 0 {
			return number, nil
		}
	}
	return "", fmt.Errorf("could not generate unique account number")
}

func (r *WalletRepo) CreateWallet(ctx context.Context, clerkUserID, email, role string) (*models.Wallet, error) {
	if role != "user" && role != "merchant" {
		role = "user"
	}

	accountNumber, err := r.generateAccountNumber(ctx)
	if err != nil {
		return nil, err
	}

	wallet := &models.Wallet{
		ID:            primitive.NewObjectID(),
		ClerkUserID:   clerkUserID,
		Email:         email,
		Balance:       0.00,
		Role:          role,
		AccountNumber: accountNumber,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}
	_, err = r.collection.InsertOne(ctx, wallet)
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
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &wallet, nil
}

// GetByAccountNumber finds a wallet by its 5-digit account number
func (r *WalletRepo) GetByAccountNumber(ctx context.Context, accountNumber string) (*models.Wallet, error) {
	var wallet models.Wallet
	err := r.collection.FindOne(ctx, bson.M{"account_number": accountNumber}).Decode(&wallet)
	if err == mongo.ErrNoDocuments {
		return nil, nil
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

// Debit removes money atomically — only if balance is sufficient
func (r *WalletRepo) Debit(ctx context.Context, clerkUserID string, amount float64) (*models.Wallet, error) {
	filter := bson.M{
		"clerk_user_id": clerkUserID,
		"balance":       bson.M{"$gte": amount},
	}
	update := bson.M{
		"$inc": bson.M{"balance": -amount},
		"$set": bson.M{"updated_at": time.Now()},
	}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated models.Wallet
	err := r.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Transfer atomically debits sender and credits receiver
func (r *WalletRepo) Transfer(ctx context.Context, senderClerkID, receiverClerkID string, amount float64) (*models.Wallet, *models.Wallet, error) {
	session, err := r.collection.Database().Client().StartSession()
	if err != nil {
		return nil, nil, err
	}
	defer session.EndSession(ctx)

	var senderWallet, receiverWallet models.Wallet

	_, err = session.WithTransaction(ctx, func(sessCtx mongo.SessionContext) (interface{}, error) {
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

// GetAllWallets returns all wallets — admin use only
func (r *WalletRepo) GetAllWallets(ctx context.Context) ([]models.Wallet, error) {
	opts := options.Find().SetSort(bson.M{"created_at": -1})
	cursor, err := r.collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var wallets []models.Wallet
	if err := cursor.All(ctx, &wallets); err != nil {
		return nil, err
	}
	return wallets, nil
}