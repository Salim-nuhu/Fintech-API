package handlers

// CreateWalletRequest represents the request body for creating a wallet
type CreateWalletRequest struct {
	Email string `json:"email" binding:"required,email" example:"ahmed@gmail.com"`
	Role  string `json:"role"  binding:"required"       example:"user"`
}

// CreditDebitRequest represents the request body for credit and debit operations
type CreditDebitRequest struct {
	Amount         float64 `json:"amount"          binding:"required,gt=0" example:"500.00"`
	IdempotencyKey string  `json:"idempotency_key" binding:"required"       example:"credit-ahmed-001"`
}

// TransferRequest represents the request body for transfers
type TransferRequest struct {
	ReceiverAccount string  `json:"receiver_account"  binding:"required"      example:"12345"`
	Amount          float64 `json:"amount"            binding:"required,gt=0"  example:"200.00"`
	IdempotencyKey  string  `json:"idempotency_key"   binding:"required"       example:"transfer-001"`
}

// WalletResponse represents a wallet in API responses
type WalletResponse struct {
	ClerkUserID string  `json:"clerk_user_id" example:"user_3B71YsFoPppGgAI0oIcXTo9KfCc"`
	Email       string  `json:"email"         example:"ahmedsalimnuhu@gmail.com"`
	Balance     float64 `json:"balance"       example:"800.00"`
	Role        string  `json:"role"          example:"user"`
}

// BalanceResponse represents the balance endpoint response
type BalanceResponse struct {
	ClerkUserID string  `json:"clerk_user_id" example:"user_3B71YsFoPppGgAI0oIcXTo9KfCc"`
	Email       string  `json:"email"         example:"ahmedsalimnuhu@gmail.com"`
	Balance     float64 `json:"balance"       example:"800.00"`
	Role        string  `json:"role"          example:"user"`
}

// CreditDebitResponse represents the response after a credit or debit
type CreditDebitResponse struct {
	Message       string  `json:"message"        example:"wallet credited successfully"`
	Amount        float64 `json:"amount"         example:"500.00"`
	BalanceBefore float64 `json:"balance_before" example:"300.00"`
	BalanceAfter  float64 `json:"balance_after"  example:"800.00"`
	TransactionID string  `json:"transaction_id" example:"64f1a2b3c4d5e6f7a8b9c0d1"`
}

// TransferResponse represents the response after a transfer
type TransferResponse struct {
	Message               string  `json:"message"                  example:"transfer successful"`
	Amount                float64 `json:"amount"                   example:"200.00"`
	SenderBalanceBefore   float64 `json:"sender_balance_before"    example:"1000.00"`
	SenderBalanceAfter    float64 `json:"sender_balance_after"     example:"800.00"`
	ReceiverBalanceBefore float64 `json:"receiver_balance_before"  example:"0.00"`
	ReceiverBalanceAfter  float64 `json:"receiver_balance_after"   example:"200.00"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error  string `json:"error"  example:"wallet not found"`
	Detail string `json:"detail" example:"mongo: no documents in result"`
}

// TransactionListResponse represents the transaction history response
type TransactionListResponse struct {
	ClerkUserID  string        `json:"clerk_user_id" example:"user_3B71YsFoPppGgAI0oIcXTo9KfCc"`
	Count        int           `json:"count"         example:"3"`
	Transactions []interface{} `json:"transactions"`
}