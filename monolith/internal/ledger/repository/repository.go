package repository

import (
	"context"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/model"
	"github.com/jmoiron/sqlx"
)

type LedgerRepository interface {
	CreateTx(ctx context.Context, tx *sqlx.Tx, entry *model.LedgerEntry) error
	GetBalanceByWalletID(ctx context.Context, walletID string) (float64, error)
	GetEntriesByWalletID(ctx context.Context, walletID string) ([]model.LedgerEntry, error)
}

type PgLedgerRepository struct {
	db *sqlx.DB
}

func NewPgLedgerRepository(db *sqlx.DB) LedgerRepository {
	return &PgLedgerRepository{db: db}
}

func (r *PgLedgerRepository) CreateTx(ctx context.Context, tx *sqlx.Tx, entry *model.LedgerEntry) error {
	query := `INSERT INTO ledger_entries (wallet_id, transaction_id, entry_type, amount) VALUES ($1, $2, $3, $4) RETURNING id`
	err := tx.QueryRowContext(ctx, query, entry.WalletID, entry.TransactionID, entry.EntryType, entry.Amount).Scan(&entry.ID)
	return err
}

func (r *PgLedgerRepository) GetBalanceByWalletID(ctx context.Context, walletID string) (float64, error) {
	var balance float64
	query := `SELECT coalesce(sum(CASE WHEN le.entry_type='credit' THEN le.amount ELSE -le.amount END), 0) as balance FROM ledger_entries le WHERE wallet_id=$1`
	err := r.db.QueryRowContext(ctx, query, walletID).Scan(&balance)
	if err != nil {
		return 0, nil
	}
	return balance, nil
}

func (r *PgLedgerRepository) GetEntriesByWalletID(ctx context.Context, walletID string) ([]model.LedgerEntry, error) {
	var entries []model.LedgerEntry
	query := `SELECT * FROM ledger_entries WHERE wallet_id=$1`
	err := r.db.SelectContext(ctx, &entries, query, walletID)
	if err != nil {
		return nil, err
	}
	return entries, nil
}
