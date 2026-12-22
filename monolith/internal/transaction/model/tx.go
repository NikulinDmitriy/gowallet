package model

import (
	"time"

	keyModel "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/money"
)

type Transaction struct {
	ID               string       `json:"id"`
	SenderWalletID   *string      `json:"sender_wallet_id" db:"sender_wallet_id"`
	ReceiverWalletID string       `json:"receiver_wallet_id" db:"receiver_wallet_id"`
	Amount           money.Amount `json:"amount"`
	Description      string       `json:"description"`
	Status           string       `json:"status"`
	CreatedAt        time.Time    `json:"created_at" db:"created_at"`
}

type TransferRequest struct {
	ReceiverEmail string       `json:"receiver_email" binding:"required,email"`
	Amount        money.Amount `json:"amount" binding:"required,gt=0"`
	Description   string       `json:"description"`
}

type TransferResult struct {
	Response *keyModel.Response
	Replayed bool
}
