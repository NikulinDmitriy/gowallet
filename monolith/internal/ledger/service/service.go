package service

import (
	"context"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/model"
	ledgerRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/repository"
	walletRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/repository"
)

type LedgerService interface {
	ReconcileWalletBalance(ctx context.Context, userID string) (bool, float64, float64, error)
	GetMutationHistory(ctx context.Context, userID string) ([]model.LedgerEntry, error)
}

type ledgerService struct {
	lRepo ledgerRepo.PgLedgerRepository
	wRepo walletRepo.PgWalletRepository
}

func NewLedgerService(lRepo ledgerRepo.PgLedgerRepository, wRepo walletRepo.PgWalletRepository) LedgerService {
	return &ledgerService{lRepo: ledgerRepo, wRepo: walletRepo}
}

func (s *ledgerService) ReconcileWalletBalance(ctx context.Context, userID string) (bool, float64, float64, error) {
	// get the user wallet data
	wallet, err := s.wRepo.GetByUserID(ctx, userID)
	if err != nil {
		return false, 0, 0, err
	}
	
	// get the sum of all entries
	calculatedBalance, err := s.lRepo.GetBalanceByWalletID(ctx, wallet.ID)
	if err != nil {
		return false, 0, 0, err
	}
	
	// check if there is discrepancy
	isConsistent := wallet.Balance == calculatedBalance
	
	return isConsistent, wallet.Balance, calculatedBalance, nil
}

func (s *ledgerService) GetMutationHistory(ctx context.Context, userID string) ([]model.LedgerEntry, error) {
	wallet, err := s.wRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	entries, err := s.lRepo.GetEntriesByWalletID(ctx, wallet.ID)
	if err != nil {
		return nil, err
	}
	return entries, nil
}
