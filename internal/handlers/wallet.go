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
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid email and role are required"})
		return
	}

	wallet, err := h.walletRepo.CreateWallet(c.Request.Context(), userID, body.Email, body.Role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create wallet"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":       "wallet created successfully",
		"clerk_user_id": wallet.ClerkUserID,
		"email":         wallet.Email,
		"balance":       wallet.Balance,
		"role":          wallet.Role,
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
    "clerk_user_id":  wallet.ClerkUserID,
    "balance":        wallet.Balance,
    "email":          wallet.Email,
    "role":           wallet.Role,
    "account_number": wallet.AccountNumber,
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
		"role":           wallet.Role,
		"account_number": wallet.AccountNumber,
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
		"account_number": wallet.AccountNumber,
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

	// Resolve receiver account number to clerk ID
	receiverWallet, err := h.walletRepo.GetByAccountNumber(c.Request.Context(), body.ReceiverAccount)
	if err != nil || receiverWallet == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "account number not found"})
		return
	}

	if senderID == receiverWallet.ClerkUserID {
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
	senderBalanceBefore  := senderWallet.Balance
	receiverBalanceBefore := receiverWallet.Balance

	updatedSender, updatedReceiver, err := h.walletRepo.Transfer(
		c.Request.Context(), senderID, receiverWallet.ClerkUserID, body.Amount,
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
		CounterpartyID: receiverWallet.ClerkUserID,
		IdempotencyKey: body.IdempotencyKey,
	}
	h.txRepo.SaveTransaction(c.Request.Context(), senderTx)

	receiverTx := &models.Transaction{
		ClerkUserID:    receiverWallet.ClerkUserID,
		Type:           models.TransactionCredit,
		Amount:         body.Amount,
		BalanceBefore:  receiverBalanceBefore,
		BalanceAfter:   updatedReceiver.Balance,
		CounterpartyID: senderID,
		IdempotencyKey: body.IdempotencyKey + "_receiver",
	}
	h.txRepo.SaveTransaction(c.Request.Context(), receiverTx)

	c.JSON(http.StatusOK, gin.H{
		"message":                 "transfer successful",
		"amount":                  body.Amount,
		"sender_balance_before":   senderBalanceBefore,
		"sender_balance_after":    updatedSender.Balance,
		"receiver_balance_before": receiverBalanceBefore,
		"receiver_balance_after":  updatedReceiver.Balance,
		"receiver_account":        body.ReceiverAccount,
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

// MerchantTopUp godoc
// @Summary      Top up a customer wallet
// @Description  Merchant transfers funds from their wallet to a customer's wallet
// @Tags         merchant
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Router       /merchant/topup [post]
func (h *WalletHandler) MerchantTopUp(c *gin.Context) {
	merchantID := c.GetString("clerk_user_id")

	var body struct {
		CustomerAccount string  `json:"customer_account"  binding:"required"`
		Amount          float64 `json:"amount"            binding:"required,gt=0"`
		IdempotencyKey  string  `json:"idempotency_key"   binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Resolve account number to wallet
	customer, err := h.walletRepo.GetByAccountNumber(c.Request.Context(), body.CustomerAccount)
	if err != nil || customer == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer account number not found"})
		return
	}

	existing, err := h.txRepo.IsIdempotencyKeySeen(c.Request.Context(), body.IdempotencyKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "idempotency check failed"})
		return
	}
	if existing != nil {
		c.JSON(http.StatusOK, gin.H{"message": "duplicate request — returning cached result"})
		return
	}

	merchant, err := h.walletRepo.GetByClerkID(c.Request.Context(), merchantID)
	if err != nil || merchant == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "merchant wallet not found"})
		return
	}
	merchantBalanceBefore := merchant.Balance
	customerBalanceBefore := customer.Balance

	updatedMerchant, updatedCustomer, err := h.walletRepo.Transfer(
		c.Request.Context(), merchantID, customer.ClerkUserID, body.Amount,
	)
	if err != nil {
		if err.Error() == "insufficient balance" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":           "insufficient merchant float",
				"current_balance": merchantBalanceBefore,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	merchantTx := &models.Transaction{
		ClerkUserID:    merchantID,
		Type:           models.TransactionTransfer,
		Amount:         body.Amount,
		BalanceBefore:  merchantBalanceBefore,
		BalanceAfter:   updatedMerchant.Balance,
		CounterpartyID: customer.ClerkUserID,
		IdempotencyKey: body.IdempotencyKey,
	}
	h.txRepo.SaveTransaction(c.Request.Context(), merchantTx)

	customerTx := &models.Transaction{
		ClerkUserID:    customer.ClerkUserID,
		Type:           models.TransactionCredit,
		Amount:         body.Amount,
		BalanceBefore:  customerBalanceBefore,
		BalanceAfter:   updatedCustomer.Balance,
		CounterpartyID: merchantID,
		IdempotencyKey: body.IdempotencyKey + "_customer",
	}
	h.txRepo.SaveTransaction(c.Request.Context(), customerTx)

	c.JSON(http.StatusOK, gin.H{
		"message":                "customer topped up successfully",
		"customer_account":       body.CustomerAccount,
		"amount":                 body.Amount,
		"customer_balance_after": updatedCustomer.Balance,
		"merchant_float_after":   updatedMerchant.Balance,
	})
}

// AdminCredit godoc
// @Summary      Credit any wallet
// @Description  Admin credits any wallet with any amount — unlimited
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Router       /admin/credit [post]
func (h *WalletHandler) AdminCredit(c *gin.Context) {
	var body struct {
		TargetClerkID  string  `json:"target_clerk_id"  binding:"required"`
		Amount         float64 `json:"amount"           binding:"required,gt=0"`
		IdempotencyKey string  `json:"idempotency_key"  binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	target, err := h.walletRepo.GetByClerkID(c.Request.Context(), body.TargetClerkID)
	if err != nil || target == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "target wallet not found"})
		return
	}
	balanceBefore := target.Balance

	updated, err := h.walletRepo.Credit(c.Request.Context(), body.TargetClerkID, body.Amount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "credit failed"})
		return
	}

	tx := &models.Transaction{
		ClerkUserID:    body.TargetClerkID,
		Type:           models.TransactionCredit,
		Amount:         body.Amount,
		BalanceBefore:  balanceBefore,
		BalanceAfter:   updated.Balance,
		IdempotencyKey: body.IdempotencyKey,
	}
	h.txRepo.SaveTransaction(c.Request.Context(), tx)

	c.JSON(http.StatusOK, gin.H{
		"message":       "wallet credited successfully",
		"target_id":     body.TargetClerkID,
		"amount":        body.Amount,
		"balance_after": updated.Balance,
	})
}

// AdminGetAllWallets godoc
// @Summary      Get all wallets
// @Description  Admin views all wallets in the system
// @Tags         admin
// @Produce      json
// @Security     BearerAuth
// @Router       /admin/wallets [get]
func (h *WalletHandler) AdminGetAllWallets(c *gin.Context) {
	wallets, err := h.walletRepo.GetAllWallets(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not fetch wallets"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"count":   len(wallets),
		"wallets": wallets,
	})
}

// LookupAccount godoc
// @Summary      Look up account by number
// @Description  Returns the email and account number for a given account number
// @Tags         wallet
// @Router       /wallet/lookup/{account} [get]
func (h *WalletHandler) LookupAccount(c *gin.Context) {
    accountNumber := c.Param("account")
    wallet, err := h.walletRepo.GetByAccountNumber(c.Request.Context(), accountNumber)
    if err != nil || wallet == nil {
        c.JSON(http.StatusNotFound, gin.H{"error": "account not found"})
        return
    }
    c.JSON(http.StatusOK, gin.H{
        "account_number": wallet.AccountNumber,
        "email":          wallet.Email,
        "role":           wallet.Role,
        "clerk_user_id":  wallet.ClerkUserID,
    })
}