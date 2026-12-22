package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/money"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/model"
	"github.com/jmoiron/sqlx"
)

var ErrVersionConflict = errors.New("wallet version mismatch")

type WalletRepository interface {
	CreateTx(ctx context.Context, tx *sqlx.Tx, w *model.Wallet) error
	GetByUserID(ctx context.Context, userID string) (*model.Wallet, error)
	GetForTransferTx(ctx context.Context, tx *sqlx.Tx, userID string) (*model.TransferWallet, error)
	UpdateBalanceTx(ctx context.Context, tx *sqlx.Tx, walletID string, newBalance money.Amount, currentVersion int) error
}

type PgWalletRepository struct {
	db *sqlx.DB
}

func NewPgWalletRepository(db *sqlx.DB) WalletRepository {
	return &PgWalletRepository{db: db}
}

func (r *PgWalletRepository) CreateTx(ctx context.Context, tx *sqlx.Tx, w *model.Wallet) error {
	query := `INSERT INTO wallets (user_id, balance, currency, status) VALUES ($1, $2, $3, $4) RETURNING id`
	return tx.QueryRowContext(ctx, query, w.UserID, w.Balance, w.Currency, w.Status).Scan(&w.ID)
}

func (r *PgWalletRepository) GetByUserID(ctx context.Context, userID string) (*model.Wallet, error) {
	var wallet model.Wallet
	query := `SELECT * FROM wallets WHERE user_id=$1`
	err := r.db.GetContext(ctx, &wallet, query, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("wallet not found")
		}
		return nil, err
	}
	return &wallet, nil
}

func (r *PgWalletRepository) GetForTransferTx(ctx context.Context, tx *sqlx.Tx, userID string) (*model.TransferWallet, error) {
	query := `SELECT id, balance, currency, status, version FROM wallets
		WHERE user_id = $1 AND deleted_at IS NULL`
	var wallet model.TransferWallet
	err := tx.GetContext(ctx, &wallet, query, userID)
	return &wallet, err
}

func (r *PgWalletRepository) UpdateBalanceTx(ctx context.Context, tx *sqlx.Tx, walletID string, newBalance money.Amount, currentVersion int) error {
	query := `UPDATE wallets SET balance=$1, version=version+1 WHERE id=$2 AND version=$3`
	result, err := tx.ExecContext(ctx, query, newBalance, walletID, currentVersion)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	// if 0 rows affected, it means database version has changed (concurrency conflict)
	if rowsAffected == 0 {
		return ErrVersionConflict
	}
	return nil
}
