package repository

import (
	"context"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/model"
	"github.com/jmoiron/sqlx"
)

type TransactionRepository interface {
	CreateTx(ctx context.Context, tx *sqlx.Tx, t *model.Transaction) error
	GetByIDTx(ctx context.Context, tx *sqlx.Tx, id string) (*model.Transaction, error)
}

type PgTransactionRepository struct{}

func (r *PgTransactionRepository) CreateTx(ctx context.Context, tx *sqlx.Tx, t *model.Transaction) error {
	const query = `INSERT INTO transactions (sender_wallet_id, receiver_wallet_id, amount, description, status)
		VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`
	return tx.QueryRowContext(ctx, query, t.SenderWalletID, t.ReceiverWalletID, t.Amount, t.Description, t.Status).Scan(&t.ID, &t.CreatedAt)
}

func (r *PgTransactionRepository) GetByIDTx(ctx context.Context, tx *sqlx.Tx, id string) (*model.Transaction, error) {
	var transaction model.Transaction
	const query = `SELECT id, sender_wallet_id, receiver_wallet_id, amount,
		coalesce(description, '') AS description, status, created_at FROM transactions WHERE id = $1`
	err := tx.GetContext(ctx, &transaction, query, id)
	if err != nil {
		return nil, err
	}
	return &transaction, nil
}
