package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"salim/internal/models"
	"salim/internal/repository"
)

type WalletHandler struct {
	walletRepo *repository.WalletRepo
	txRepo     *repository.TransactionRepo
}

func NewWalletHandler(walletRepo *repository.WalletRepo, txRepo *repository.TransactionRepo) *WalletHandler {
	return &WalletHandler{
		walletRepo: walletRepo,
		txRepo:     txRepo,
	}
}

// CreateWallet godoc
// @Summary      Create a new wallet
// @Description  Creates a new wallet for the authenticated Clerk user.
// @Description  Each user can only have one wallet.
// @Description  The wallet starts with a balance of 0.
// @Description   create
// @Tags         wallet
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      CreateWalletRequest  true  "User email address"
// @Success      201   {object}  WalletResponse
// @Failure      400   {object}  ErrorResponse  "Invalid email"
// @Failure      401   {object}  ErrorResponse  "Missing or invalid JWT token"
// @Failure      409   {object}  ErrorResponse  "Wallet already exists for this user"
// @Router       /wallet/create [post]
func (h *WalletHandler) CreateWallet(c *gin.Context) {
	userID := c.GetString("clerk_user_id")

	existing, err := h.walletRepo.GetByClerkID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not check wallet"})
		return
	}
	if existing != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "wallet already exists"})
		return
	}

	var body CreateWalletRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid email is required"})
		return
	}

	wallet, err := h.walletRepo.CreateWallet(c.Request.Context(), userID, body.Email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create wallet"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":       "wallet created successfully",
		"clerk_user_id": wallet.ClerkUserID,
		"email":         wallet.Email,
		"balance":       wallet.Balance,
	})
}

// GetBalance godoc
// @Summary      Get wallet balance
// @Description  Returns the current balance and details of the authenticated user's wallet.
// @Tags         wallet
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  BalanceResponse
// @Failure      401  {object}  ErrorResponse  "Missing or invalid JWT token"
// @Failure      404  {object}  ErrorResponse  "Wallet not found — create one first"
// @Router       /wallet/balance [get]
func (h *WalletHandler) GetBalance(c *gin.Context) {
	userID := c.GetString("clerk_user_id")
	wallet, err := h.walletRepo.GetByClerkID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not fetch wallet"})
		return
	}
	if wallet == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"clerk_user_id": wallet.ClerkUserID,
		"balance":       wallet.Balance,
		"email":         wallet.Email,
	})
}

// Credit godoc
// @Summary      Credit wallet
// @Description  Adds money to the authenticated user's wallet.
// @Description  Requires a unique idempotency_key to prevent duplicate deposits.
// @Description  Sending the same idempotency_key twice returns the original result without crediting again.
// @Tags         wallet
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      CreditDebitRequest  true  "Amount and idempotency key"
// @Success      200   {object}  CreditDebitResponse
// @Failure      400   {object}  ErrorResponse  "Invalid amount or missing idempotency key"
// @Failure      401   {object}  ErrorResponse  "Missing or invalid JWT token"
// @Failure      404   {object}  ErrorResponse  "Wallet not found"
// @Router       /wallet/credit [post]
func (h *WalletHandler) Credit(c *gin.Context) {
	userID := c.GetString("clerk_user_id")

	var body CreditDebitRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	existing, err := h.txRepo.IsIdempotencyKeySeen(c.Request.Context(), body.IdempotencyKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "idempotency check failed", "detail": err.Error()})
		return
	}
	if existing != nil {
		c.JSON(http.StatusOK, gin.H{
			"message":        "duplicate request — returning cached result",
			"transaction_id": existing.ID,
		})
		return
	}

	wallet, err := h.walletRepo.GetByClerkID(c.Request.Context(), userID)
	if err != nil || wallet == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
		return
	}
	balanceBefore := wallet.Balance

	updated, err := h.walletRepo.Credit(c.Request.Context(), userID, body.Amount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "credit failed", "detail": err.Error()})
		return
	}

	tx := &models.Transaction{
		ClerkUserID:    userID,
		Type:           models.TransactionCredit,
		Amount:         body.Amount,
		BalanceBefore:  balanceBefore,
		BalanceAfter:   updated.Balance,
		IdempotencyKey: body.IdempotencyKey,
	}
	if err := h.txRepo.SaveTransaction(c.Request.Context(), tx); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save transaction", "detail": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "wallet credited successfully",
		"amount":         body.Amount,
		"balance_before": balanceBefore,
		"balance_after":  updated.Balance,
		"transaction_id": tx.ID,
	})
}

// Debit godoc
// @Summary      Debit wallet
// @Description  Deducts money from the authenticated user's wallet.
// @Description  The operation is atomic — if the balance is insufficient the wallet is not touched.
// @Description  Requires a unique idempotency_key to prevent duplicate withdrawals.
// @Tags         wallet
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      CreditDebitRequest  true  "Amount and idempotency key"
// @Success      200   {object}  CreditDebitResponse
// @Failure      400   {object}  ErrorResponse  "Invalid amount or missing idempotency key"
// @Failure      401   {object}  ErrorResponse  "Missing or invalid JWT token"
// @Failure      422   {object}  ErrorResponse  "Insufficient balance"
// @Router       /wallet/debit [post]
func (h *WalletHandler) Debit(c *gin.Context) {
	userID := c.GetString("clerk_user_id")

	var body CreditDebitRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	existing, err := h.txRepo.IsIdempotencyKeySeen(c.Request.Context(), body.IdempotencyKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "idempotency check failed", "detail": err.Error()})
		return
	}
	if existing != nil {
		c.JSON(http.StatusOK, gin.H{
			"message":        "duplicate request — returning cached result",
			"transaction_id": existing.ID,
		})
		return
	}

	wallet, err := h.walletRepo.GetByClerkID(c.Request.Context(), userID)
	if err != nil || wallet == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
		return
	}
	balanceBefore := wallet.Balance

	updated, err := h.walletRepo.Debit(c.Request.Context(), userID, body.Amount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "debit failed", "detail": err.Error()})
		return
	}
	if updated == nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":            "insufficient balance",
			"current_balance":  balanceBefore,
			"amount_requested": body.Amount,
		})
		return
	}

	tx := &models.Transaction{
		ClerkUserID:    userID,
		Type:           models.TransactionDebit,
		Amount:         body.Amount,
		BalanceBefore:  balanceBefore,
		BalanceAfter:   updated.Balance,
		IdempotencyKey: body.IdempotencyKey,
	}
	if err := h.txRepo.SaveTransaction(c.Request.Context(), tx); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save transaction", "detail": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "wallet debited successfully",
		"amount":         body.Amount,
		"balance_before": balanceBefore,
		"balance_after":  updated.Balance,
		"transaction_id": tx.ID,
	})
}

// Transfer godoc
// @Summary      Transfer funds
// @Description  Atomically transfers money from the authenticated user to another wallet
// @Tags         wallet
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      TransferRequest  true  "Transfer request"
// @Success      200   {object}  map[string]interface{}
// @Failure      400   {object}  map[string]interface{}
// @Failure      422   {object}  map[string]interface{}
// @Router       /wallet/transfer [post]
func (h *WalletHandler) Transfer(c *gin.Context) {
	senderID := c.GetString("clerk_user_id")

	var body TransferRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if senderID == body.ReceiverClerkID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot transfer to yourself"})
		return
	}

	existing, err := h.txRepo.IsIdempotencyKeySeen(c.Request.Context(), body.IdempotencyKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "idempotency check failed", "detail": err.Error()})
		return
	}
	if existing != nil {
		c.JSON(http.StatusOK, gin.H{
			"message":        "duplicate request — returning cached result",
			"transaction_id": existing.ID,
		})
		return
	}

	senderWallet, err := h.walletRepo.GetByClerkID(c.Request.Context(), senderID)
	if err != nil || senderWallet == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "sender wallet not found"})
		return
	}
	senderBalanceBefore := senderWallet.Balance

	receiverWallet, err := h.walletRepo.GetByClerkID(c.Request.Context(), body.ReceiverClerkID)
	if err != nil || receiverWallet == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "receiver wallet not found"})
		return
	}
	receiverBalanceBefore := receiverWallet.Balance

	updatedSender, updatedReceiver, err := h.walletRepo.Transfer(
		c.Request.Context(),
		senderID,
		body.ReceiverClerkID,
		body.Amount,
	)
	if err != nil {
		if err.Error() == "insufficient balance" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":            "insufficient balance",
				"current_balance":  senderBalanceBefore,
				"amount_requested": body.Amount,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "transfer failed", "detail": err.Error()})
		return
	}

	senderTx := &models.Transaction{
		ClerkUserID:    senderID,
		Type:           models.TransactionTransfer,
		Amount:         body.Amount,
		BalanceBefore:  senderBalanceBefore,
		BalanceAfter:   updatedSender.Balance,
		CounterpartyID: body.ReceiverClerkID,
		IdempotencyKey: body.IdempotencyKey,
	}
	if err := h.txRepo.SaveTransaction(c.Request.Context(), senderTx); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save transaction", "detail": err.Error()})
		return
	}

	receiverTx := &models.Transaction{
		ClerkUserID:    body.ReceiverClerkID,
		Type:           models.TransactionCredit,
		Amount:         body.Amount,
		BalanceBefore:  receiverBalanceBefore,
		BalanceAfter:   updatedReceiver.Balance,
		CounterpartyID: senderID,
		IdempotencyKey: body.IdempotencyKey + "_receiver",
	}
	if err := h.txRepo.SaveTransaction(c.Request.Context(), receiverTx); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save receiver transaction", "detail": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":                 "transfer successful",
		"amount":                  body.Amount,
		"sender_balance_before":   senderBalanceBefore,
		"sender_balance_after":    updatedSender.Balance,
		"receiver_balance_before": receiverBalanceBefore,
		"receiver_balance_after":  updatedReceiver.Balance,
	})
}

// GetTransactions godoc
// @Summary      Get transaction history
// @Description  Returns all transactions for the authenticated user in reverse chronological order.
// @Description  Each transaction includes the type (credit/debit/transfer), amount,
// @Description  balance before and after, counterparty ID for transfers, and timestamp.
// @Tags         wallet
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  TransactionListResponse
// @Failure      401  {object}  ErrorResponse  "Missing or invalid JWT token"
// @Failure      500  {object}  ErrorResponse  "Database error"
// @Router       /wallet/transactions [get]
func (h *WalletHandler) GetTransactions(c *gin.Context) {
	userID := c.GetString("clerk_user_id")

	transactions, err := h.txRepo.GetTransactions(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "could not fetch transactions",
			"detail": err.Error(),
		})
		return
	}

	if transactions == nil {
		transactions = []models.Transaction{}
	}

	c.JSON(http.StatusOK, gin.H{
		"clerk_user_id": userID,
		"count":         len(transactions),
		"transactions":  transactions,
	})
}
