package model

import "time"

// Body is the exact JSON sent to the client. A nil body denotes a pre-migration transfer.
type Response struct {
	RequestHash   []byte    `json:"request_hash"`
	TransactionID string    `json:"transaction_id"`
	StatusCode    int       `json:"status_code"`
	Body          []byte    `json:"body"`
	ExpiresAt     time.Time `json:"expires_at"`
}
