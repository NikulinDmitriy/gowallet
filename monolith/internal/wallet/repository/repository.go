package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/model"
	"github.com/jmoiron/sqlx"
)

type WalletRepository interface {
	CreateTx(ctx context.Context, tx *sqlx.Tx, w *model.Wallet) error
	GetByUserID(ctx context.Context, userID string) (*model.Wallet, error)
}

type PgWalletRepository struct {
	db *sqlx.DB
}

func NewPgWalletRepository(db *sqlx.DB) WalletRepository {
	return &PgWalletRepository{db: db}
}

func (r *PgWalletRepository) CreateTx(ctx context.Context, tx *sqlx.Tx, w *model.Wallet) error {
	query := `INSERT INTO wallets (user_id, balance, currency, status) VALUES ($1, $2, $3, $4) RETURNING id`
	return r.db.QueryRowContext(ctx, query, w.UserID, w.Balance, w.Currency, w.Status).Scan(&w.ID)
}

func (r *PgWalletRepository) GetByUserID(ctx context.Context, userID string) (*model.Wallet, error) {
	var wallet model.Wallet
	query := `SELECT * FROM wallets WHERE user_id=$1`
	err := r.db.GetContext(ctx, &wallet, query, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("wallet not found")
		}
		fmt.Println(err)
		return nil, err
	}
	return &wallet, nil
}
