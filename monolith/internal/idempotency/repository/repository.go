package repository

import (
	"context"
	"errors"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/jmoiron/sqlx"
)

type Repository interface {
	ReserveTx(context.Context, *sqlx.Tx, model.Key, []byte) (string, error)
	GetTx(context.Context, *sqlx.Tx, model.Key) (*model.Reservation, error)
	CompleteTx(context.Context, *sqlx.Tx, string, string) error
}

type PgRepository struct{}

func (PgRepository) ReserveTx(ctx context.Context, tx *sqlx.Tx, key model.Key, hash []byte) (string, error) {
	const query = `INSERT INTO idempotency_keys (user_id, operation, idempotency_key, request_hash)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, operation, idempotency_key) DO NOTHING
		RETURNING id`
	var id string
	err := tx.QueryRowContext(ctx, query, key.UserID, key.Operation, key.Value.String(), hash).Scan(&id)
	return id, err
}

func (PgRepository) GetTx(ctx context.Context, tx *sqlx.Tx, key model.Key) (*model.Reservation, error) {
	const query = `SELECT id, request_hash, transaction_id FROM idempotency_keys
		WHERE user_id = $1 AND operation = $2 AND idempotency_key = $3`
	var r model.Reservation
	err := tx.GetContext(ctx, &r, query, key.UserID, key.Operation, key.Value.String())
	return &r, err
}

func (PgRepository) CompleteTx(ctx context.Context, tx *sqlx.Tx, id, transactionID string) error {
	const query = `UPDATE idempotency_keys
		SET status = 'completed', transaction_id = $2, completed_at = clock_timestamp()
		WHERE id = $1 AND status = 'processing'`
	result, err := tx.ExecContext(ctx, query, id, transactionID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("idempotency reservation not found or already completed")
	}
	return nil
}
