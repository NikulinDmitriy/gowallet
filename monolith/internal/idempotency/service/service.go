package service

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	appError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/repository"
	"github.com/jmoiron/sqlx"
)

type Service struct {
	repo repository.Repository
}

func New(repo repository.Repository) *Service {
	return &Service{repo: repo}
}

// ReserveTx returns a new reservation or the committed transaction to replay.
// The insert waits for a concurrent owner. At READ COMMITTED a separate SELECT
// then sees that owner's commit; if it rolled back, our insert succeeds instead.
func (s *Service) ReserveTx(ctx context.Context, tx *sqlx.Tx, key model.Key, hash []byte) (*model.Reservation, error) {
	id, err := s.repo.ReserveTx(ctx, tx, key, hash)
	if err == nil {
		return &model.Reservation{ID: id, RequestHash: hash}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	existing, err := s.repo.GetTx(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(existing.RequestHash, hash) {
		return nil, appError.ErrKeyReused
	}
	if existing.TransactionID == nil {
		return nil, appError.ErrTransferBusy
	}
	return existing, nil
}

func (s *Service) CompleteTx(ctx context.Context, tx *sqlx.Tx, id, transactionID string) error {
	return s.repo.CompleteTx(ctx, tx, id, transactionID)
}
