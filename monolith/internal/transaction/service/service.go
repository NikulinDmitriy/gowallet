package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	
	customError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	keyModel "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	idempotency "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/service"
	ledgerModel "github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/model"
	ledgerRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/repository"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/money"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/model"
	txRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/repository"
	userRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
	walletRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

type TransactionService interface {
	Transfer(ctx context.Context, senderUserID string, key uuid.UUID, req model.TransferRequest) (*model.TransferResult, error)
}

type transactionService struct {
	db     *sqlx.DB
	txRepo txRepo.TransactionRepository
	uRepo  userRepo.UserRepository
	wRepo  walletRepo.WalletRepository
	lRepo  ledgerRepo.LedgerRepository
	keys   *idempotency.Service
}

func NewTransactionService(db *sqlx.DB, transactions txRepo.TransactionRepository, users userRepo.UserRepository,
	wallets walletRepo.WalletRepository, ledger ledgerRepo.LedgerRepository, keys *idempotency.Service) TransactionService {
	return &transactionService{db: db, txRepo: transactions, uRepo: users, wRepo: wallets, lRepo: ledger, keys: keys}
}

func (s *transactionService) Transfer(ctx context.Context, senderUserID string, key uuid.UUID, req model.TransferRequest) (*model.TransferResult, error) {
	if key == uuid.Nil {
		return nil, customError.ErrInvalidKey
	}
	req.ReceiverEmail = strings.ToLower(req.ReceiverEmail)
	if req.Amount <= 0 || req.Amount > money.MaxAmount || req.ReceiverEmail == "" || strings.ContainsAny(req.ReceiverEmail, "\r\n") {
		return nil, customError.ErrBadRequest
	}
	
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	scope := keyModel.Key{UserID: senderUserID, Operation: "transfer", Value: key}
	result, err := s.transfer(ctx, scope, req)
	if err != nil {
		return nil, transferError(ctx, err)
	}
	slog.InfoContext(ctx, "transfer succeeded", "transaction_id", result.Response.TransactionID, "replayed", result.Replayed)
	return result, nil
}

func (s *transactionService) transfer(ctx context.Context, key keyModel.Key, req model.TransferRequest) (*model.TransferResult, error) {
	hash := sha256.Sum256([]byte(strconv.FormatInt(int64(req.Amount), 10) + "\n" + req.ReceiverEmail + "\n" + req.Description))
	cached, err := s.keys.GetCached(ctx, key, hash[:])
	if err != nil {
		return nil, err
	}
	if cached != nil {
		return &model.TransferResult{Response: cached, Replayed: true}, nil
	}
	
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	
	reservation, err := s.keys.ReserveTx(ctx, tx, key, hash[:])
	if err != nil {
		return nil, err
	}
	response := reservation.Response
	replayed := response != nil
	if !replayed {
		transaction, err := s.executeTransfer(ctx, tx, key.UserID, req)
		if err != nil {
			return nil, err
		}
		response = &keyModel.Response{RequestHash: hash[:], TransactionID: transaction.ID}
		if err := serializeTransfer(response, transaction); err != nil {
			return nil, err
		}
		response.ExpiresAt, err = s.keys.CompleteTx(ctx, tx, reservation.ID, response)
		if err != nil {
			return nil, err
		}
	} else if response.Body == nil {
		// Keys completed before migration 000003 only stored the transaction ID.
		original, err := s.txRepo.GetByIDTx(ctx, tx, response.TransactionID)
		if err != nil {
			return nil, err
		}
		if err := serializeTransfer(response, original); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.keys.CacheBestEffort(ctx, key, response)
	return &model.TransferResult{Response: response, Replayed: replayed}, nil
}

func serializeTransfer(response *keyModel.Response, transaction *model.Transaction) error {
	transaction.CreatedAt = transaction.CreatedAt.UTC()
	body, err := json.Marshal(map[string]any{"success": true, "data": transaction})
	if err != nil {
		return err
	}
	response.StatusCode = http.StatusCreated
	response.Body = body
	return nil
}

func (s *transactionService) executeTransfer(ctx context.Context, tx *sqlx.Tx, senderUserID string, req model.TransferRequest) (*model.Transaction, error) {
	receiverID, err := s.uRepo.FindIDByEmailTx(ctx, tx, req.ReceiverEmail)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, customError.NewAppError(http.StatusNotFound, "RECEIVER_NOT_FOUND", "Receiver not found")
	}
	if err != nil {
		return nil, err
	}
	senderWallet, err := s.wRepo.GetForTransferTx(ctx, tx, senderUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, customError.NewAppError(http.StatusNotFound, "SENDER_WALLET_NOT_FOUND", "Sender wallet not found")
	}
	if err != nil {
		return nil, err
	}
	receiverWallet, err := s.wRepo.GetForTransferTx(ctx, tx, receiverID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, customError.NewAppError(http.StatusNotFound, "RECEIVER_WALLET_NOT_FOUND", "Receiver wallet not found")
	}
	if err != nil {
		return nil, err
	}
	
	if senderWallet.ID == receiverWallet.ID {
		return nil, customError.NewAppError(http.StatusBadRequest, "INVALID_TRANSFER", "Cannot transfer to self")
	}
	
	if senderWallet.Status != "active" || receiverWallet.Status != "active" || senderWallet.Currency != receiverWallet.Currency {
		return nil, customError.NewAppError(http.StatusBadRequest, "INVALID_TRANSFER", "Wallet status or currency does not permit this transfer")
	}
	if senderWallet.Balance < req.Amount {
		return nil, customError.NewAppError(http.StatusBadRequest, "INSUFFICIENT_BALANCE", "Insufficient balance")
	}
	if receiverWallet.Balance+req.Amount > money.MaxAmount {
		return nil, customError.NewAppError(http.StatusBadRequest, "BALANCE_LIMIT", "Receiver balance would exceed the limit")
	}
	
	senderWallet.Balance -= req.Amount
	receiverWallet.Balance += req.Amount
	// Acquire write locks in a stable order even for simultaneous A→B and B→A.
	first, second := senderWallet, receiverWallet
	if first.ID > second.ID {
		first, second = second, first
	}
	if err := s.wRepo.UpdateBalanceTx(ctx, tx, first.ID, first.Balance, first.Version); err != nil {
		return nil, err
	}
	if err := s.wRepo.UpdateBalanceTx(ctx, tx, second.ID, second.Balance, second.Version); err != nil {
		return nil, err
	}
	
	transaction := &model.Transaction{
		SenderWalletID:   &senderWallet.ID,
		ReceiverWalletID: receiverWallet.ID,
		Amount:           req.Amount,
		Description:      req.Description,
		Status:           "success",
	}
	
	if err := s.txRepo.CreateTx(ctx, tx, transaction); err != nil {
		return nil, err
	}
	
	debitEntry := &ledgerModel.LedgerEntry{
		WalletID:      senderWallet.ID,
		TransactionID: transaction.ID,
		EntryType:     "debit",
		Amount:        req.Amount,
	}
	if err := s.lRepo.CreateTx(ctx, tx, debitEntry); err != nil {
		return nil, err
	}
	
	creditEntry := &ledgerModel.LedgerEntry{
		WalletID:      receiverWallet.ID,
		TransactionID: transaction.ID,
		EntryType:     "credit",
		Amount:        req.Amount,
	}
	if err := s.lRepo.CreateTx(ctx, tx, creditEntry); err != nil {
		return nil, err
	}
	return transaction, nil
}

func transferError(ctx context.Context, err error) error {
	var appErr *customError.AppError
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, walletRepo.ErrVersionConflict):
		return customError.ErrConcurrencyConflict
	case ctx.Err() != nil, errors.Is(err, context.DeadlineExceeded):
		return customError.ErrTransferBusy
	case errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001" || pgErr.Code == "55P03"):
		return customError.ErrTransferBusy
	default:
		slog.ErrorContext(ctx, "transfer failed", "error", err)
		return customError.ErrInternalServer
	}
}
