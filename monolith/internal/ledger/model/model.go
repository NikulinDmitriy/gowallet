package model

import (
	"time"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/money"
)

type LedgerEntry struct {
	ID            string       `json:"id"`
	WalletID      string       `json:"wallet_id" db:"wallet_id"`
	TransactionID string       `json:"transaction_id" db:"transaction_id"`
	EntryType     string       `json:"entry_type" db:"entry_type"`
	Amount        money.Amount `json:"amount"`
	CreatedAt     time.Time    `json:"created_at" db:"created_at"`
}
