package repository

import (
	"context"
	"time"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/jmoiron/sqlx"
)

type Repository interface {
	ReserveTx(context.Context, *sqlx.Tx, model.Key, []byte) (string, error)
	GetTx(context.Context, *sqlx.Tx, model.Key) (*model.Response, error)
	CompleteTx(context.Context, *sqlx.Tx, string, *model.Response) (time.Time, error)
}

type PgRepository struct{}

func (PgRepository) ReserveTx(ctx context.Context, tx *sqlx.Tx, key model.Key, hash []byte) (string, error) {
	const query = `INSERT INTO idempotency_keys (user_id, operation, idempotency_key, request_hash)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, operation, idempotency_key) DO UPDATE SET
		    id = EXCLUDED.id, request_hash = EXCLUDED.request_hash,
		    status = 'processing', created_at = clock_timestamp(),
		    transaction_id = NULL, completed_at = NULL, expires_at = NULL,
		    response_status = NULL, response_body = NULL
		WHERE idempotency_keys.status = 'completed'
		  AND idempotency_keys.expires_at <= clock_timestamp()
		RETURNING id`
	var id string
	err := tx.QueryRowContext(ctx, query, key.UserID, key.Operation, key.Value.String(), hash).Scan(&id)
	return id, err
}

func (PgRepository) GetTx(ctx context.Context, tx *sqlx.Tx, key model.Key) (*model.Response, error) {
	const query = `SELECT request_hash, transaction_id, coalesce(response_status, 0), response_body, expires_at
		FROM idempotency_keys WHERE user_id = $1 AND operation = $2 AND idempotency_key = $3
		  AND status = 'completed' AND expires_at > clock_timestamp()`
	var r model.Response
	err := tx.QueryRowContext(ctx, query, key.UserID, key.Operation, key.Value.String()).Scan(
		&r.RequestHash, &r.TransactionID, &r.StatusCode, &r.Body, &r.ExpiresAt)
	return &r, err
}

func (PgRepository) CompleteTx(ctx context.Context, tx *sqlx.Tx, id string, response *model.Response) (time.Time, error) {
	const query = `UPDATE idempotency_keys
		SET status = 'completed', transaction_id = $2, response_status = $3, response_body = $4,
		    completed_at = statement_timestamp(), expires_at = statement_timestamp() + interval '24 hours'
		WHERE id = $1 AND status = 'processing'
		RETURNING expires_at`
	var expiresAt time.Time
	err := tx.QueryRowContext(ctx, query, id, response.TransactionID, response.StatusCode, response.Body).Scan(&expiresAt)
	return expiresAt, err
}

func DeleteExpired(ctx context.Context, db *sqlx.DB, limit int) (int64, error) {
	const query = `DELETE FROM idempotency_keys WHERE id IN (
		SELECT id FROM idempotency_keys
		WHERE status = 'completed' AND expires_at <= statement_timestamp()
		ORDER BY expires_at LIMIT $1 FOR UPDATE SKIP LOCKED
	)`
	result, err := db.ExecContext(ctx, query, limit)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
