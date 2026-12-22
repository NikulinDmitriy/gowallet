package service

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	appError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/repository"
	"github.com/jmoiron/sqlx"
)

type Cache interface {
	Get(context.Context, model.Key) (*model.Response, error)
	Set(context.Context, model.Key, *model.Response) error
}

type Service struct {
	repo  repository.Repository
	cache Cache
}

func New(repo repository.Repository, cache Cache) *Service {
	return &Service{repo: repo, cache: cache}
}

const cacheTimeout = 100 * time.Millisecond

func (s *Service) GetCached(ctx context.Context, key model.Key, hash []byte) (*model.Response, error) {
	if s.cache == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	response, err := s.cache.Get(ctx, key)
	if err != nil {
		slog.WarnContext(ctx, "idempotency cache read failed", "error", err)
		return nil, nil
	}
	if response != nil && !bytes.Equal(response.RequestHash, hash) {
		return nil, appError.ErrKeyReused
	}
	return response, nil
}

func (s *Service) CacheBestEffort(ctx context.Context, key model.Key, response *model.Response) {
	if s.cache == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	if err := s.cache.Set(ctx, key, response); err != nil {
		slog.WarnContext(ctx, "idempotency cache write failed", "error", err)
	}
}

// At READ COMMITTED a separate SELECT sees the concurrent owner's commit.
// Retry once if the key expired between reservation and lookup.
func (s *Service) ReserveTx(ctx context.Context, tx *sqlx.Tx, key model.Key, hash []byte) (*model.Reservation, error) {
	for range 2 {
		id, err := s.repo.ReserveTx(ctx, tx, key, hash)
		if err == nil {
			return &model.Reservation{ID: id}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		response, err := s.repo.GetTx(ctx, tx, key)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(response.RequestHash, hash) {
			return nil, appError.ErrKeyReused
		}
		return &model.Reservation{Response: response}, nil
	}
	return nil, appError.ErrTransferBusy
}

func (s *Service) CompleteTx(ctx context.Context, tx *sqlx.Tx, id string, response *model.Response) (time.Time, error) {
	return s.repo.CompleteTx(ctx, tx, id, response)
}
