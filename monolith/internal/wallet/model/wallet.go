package model

import "time"

type Wallet struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id" db:"user_id"`
	Balance   float64    `json:"balance"`
	Currency  string     `json:"currency"`
	Status    string     `json:"status"`  // active, frozen
	Version   int        `json:"version"` // used for concurrency control
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt time.Time  `json:"updated_at" db:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}
