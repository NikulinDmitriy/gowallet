package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/auth"
	keyRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/repository"
	keys "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/service"
	ledger "github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/repository"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/middleware"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/handler"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/model"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/repository"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/service"
	users "github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
	wallets "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

func migrate(t *testing.T, db *sqlx.DB, file string) {
	t.Helper()
	query, err := os.ReadFile(filepath.Join("..", "..", "..", "db", "migrations", file))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(query)); err != nil {
		t.Fatal(err)
	}
}

func testDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "transfer_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.RuntimeParams["search_path"] = schema
	db := sqlx.NewDb(stdlib.OpenDB(*cfg), "pgx")
	db.SetMaxOpenConns(12)
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	db.MustExec("CREATE SCHEMA " + schema)
	migrate(t, db, "000001_create-wallets.up.sql")
	db.MustExec(`INSERT INTO users (full_name, email, password_hash) VALUES
		('Alice', 'alice@example.com', 'unused'), ('Bob', 'bob@example.com', 'unused'),
		('Carol', 'carol@example.com', 'unused');
		INSERT INTO wallets (user_id, balance) SELECT id, 100 FROM users;`)
	return db
}

func transferRouter(db *sqlx.DB) http.Handler {
	svc := service.NewTransactionService(db, &repository.PgTransactionRepository{}, users.NewPgRepository(db),
		wallets.NewPgWalletRepository(db), ledger.NewPgLedgerRepository(db), keys.New(keyRepo.PgRepository{}))
	logger.InitLogger()
	router := gin.New()
	router.Use(middleware.ErrorHandler(), middleware.AuthMiddleware())
	router.POST(transferPath, handler.NewTransactionHandler(svc).Transfer)
	return router
}

func token(t *testing.T, db *sqlx.DB, email string) string {
	t.Helper()
	var id string
	if err := db.Get(&id, "SELECT id FROM users WHERE email = $1", email); err != nil {
		t.Fatal(err)
	}
	value, err := auth.GenerateToken(id, email, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func post(ctx context.Context, router http.Handler, jwt, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, transferPath, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func checkState(t *testing.T, db *sqlx.DB, count int) {
	t.Helper()
	var ok bool
	err := db.Get(&ok, `SELECT
		(SELECT count(*) FROM transactions) = $1
		AND (SELECT count(*) FROM idempotency_keys) = $1
		AND (SELECT count(*) FROM idempotency_keys WHERE status = 'completed') = $1
		AND (SELECT count(*) FROM ledger_entries) = 2 * $1
		AND (SELECT count(*) FROM ledger_entries WHERE entry_type = 'debit' AND amount = 10.10) = $1
		AND (SELECT count(*) FROM ledger_entries WHERE entry_type = 'credit' AND amount = 10.10) = $1
		AND (SELECT balance FROM wallets JOIN users ON user_id = users.id WHERE full_name = 'Alice') = 100 - $1 * 10.10
		AND (SELECT balance FROM wallets JOIN users ON user_id = users.id WHERE full_name = 'Bob') = 100 + $1 * 10.10`, count)
	if err != nil || !ok {
		t.Fatalf("expected %d transfers with matching balances, ledger and reservations: %v", count, err)
	}
}

func TestConcurrentTransfers(t *testing.T) {
	db := testDB(t)
	migrate(t, db, "000002_create-idempotency-keys.up.sql")
	router := transferRouter(db)
	alice := token(t, db, "alice@example.com")
	key := uuid.NewString()
	const n = 100
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, n)
	for range n {
		go func() {
			<-start
			results <- post(t.Context(), router, alice, key, payload)
		}()
	}
	close(start)
	var original string
	created := 0
	for range n {
		rec := <-results
		if rec.Code != http.StatusCreated {
			t.Errorf("got %d: %s", rec.Code, rec.Body)
			continue
		}
		switch rec.Header().Get("Idempotency-Replayed") {
		case "false":
			created++
		case "true":
		default:
			t.Error("missing replay header")
		}
		if original == "" {
			original = rec.Body.String()
		} else if rec.Body.String() != original {
			t.Errorf("inconsistent response: %s vs %s", rec.Body, original)
		}
	}
	if created != 1 {
		t.Fatalf("got %d original responses; expected one", created)
	}
	var response struct{ Data model.Transaction }
	if err := json.Unmarshal([]byte(original), &response); err != nil || response.Data.ID == "" ||
		response.Data.CreatedAt.IsZero() || response.Data.Amount != 1010 {
		t.Fatalf("invalid transaction: %s (%v)", original, err)
	}
	checkState(t, db, 1)

	// A new service instance must replay without executing the business logic again.
	router = transferRouter(db)
	retry := post(t.Context(), router, alice, strings.ToUpper(key), `{"amount":10.1,"receiver_email":"bob@example.com","description":"Lunch"}`)
	if retry.Code != 201 || retry.Header().Get("Idempotency-Replayed") != "true" || retry.Body.String() != original {
		t.Fatalf("retry failed: %s", retry.Body)
	}
	for _, changed := range []string{
		strings.ReplaceAll(payload, "10.10", "20.10"),
		strings.ReplaceAll(payload, "Bob", "Carol"),
		strings.ReplaceAll(payload, "Lunch", "Dinner"),
	} {
		rec := post(t.Context(), router, alice, key, changed)
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), "IDEMPOTENCY_KEY_REUSED") {
			t.Errorf("expected payload conflict: %d %s", rec.Code, rec.Body)
		}
	}
	checkState(t, db, 1)
	if rec := post(t.Context(), router, alice, uuid.NewString(), payload); rec.Code != 201 {
		t.Fatalf("new key rejected: %s", rec.Body)
	}
	checkState(t, db, 2)
	carol := token(t, db, "carol@example.com")
	rec := post(t.Context(), router, carol, key, payload)
	if rec.Code != 201 || rec.Header().Get("Idempotency-Replayed") != "false" || rec.Body.String() == original {
		t.Fatalf("same key from a different sender: %s", rec.Body)
	}
}

func TestTransferRollback(t *testing.T) {
	db := testDB(t)
	migrate(t, db, "000002_create-idempotency-keys.up.sql")
	router := transferRouter(db)
	alice := token(t, db, "alice@example.com")
	key := uuid.NewString()
	rec := post(t.Context(), router, alice, key, strings.ReplaceAll(payload, "10.10", "110.10"))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "INSUFFICIENT_BALANCE") {
		t.Fatalf("expected insufficient funds: %d %s", rec.Code, rec.Body)
	}
	checkState(t, db, 0)
	db.MustExec(`ALTER TABLE ledger_entries ADD CONSTRAINT fail_credit CHECK (entry_type != 'credit')`)
	if rec := post(t.Context(), router, alice, key, payload); rec.Code != 500 {
		t.Fatalf("expected credit failure: %d %s", rec.Code, rec.Body)
	}
	checkState(t, db, 0)
	db.MustExec(`ALTER TABLE ledger_entries DROP CONSTRAINT fail_credit`)
	if rec := post(t.Context(), router, alice, key, payload); rec.Code != 201 {
		t.Fatalf("retry failed: %d %s", rec.Code, rec.Body)
	}
	checkState(t, db, 1)
}

func TestReservationTimeout(t *testing.T) {
	db := testDB(t)
	migrate(t, db, "000002_create-idempotency-keys.up.sql")
	router := transferRouter(db)
	alice := token(t, db, "alice@example.com")
	key := uuid.NewString()
	tx := db.MustBegin()
	defer tx.Rollback()
	tx.MustExec(`INSERT INTO idempotency_keys (user_id, operation, idempotency_key, request_hash)
		SELECT id, 'transfer', $1, sha256(''::bytea) FROM users WHERE full_name = 'Alice'`, key)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	rec := post(ctx, router, alice, key, payload)
	if rec.Code != 503 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected retryable timeout: %d %s", rec.Code, rec.Body)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if rec := post(t.Context(), router, alice, key, payload); rec.Code != 201 {
		t.Fatalf("retry failed: %d %s", rec.Code, rec.Body)
	}
	checkState(t, db, 1)
}

func TestLegacyTransferReplay(t *testing.T) {
	db := testDB(t)
	key := uuid.NewString()
	var id string
	err := db.Get(&id, `INSERT INTO transactions (sender_wallet_id, receiver_wallet_id, amount, description, idempotency_key)
		SELECT a.id, b.id, 10.10, 'Lunch', $1 FROM wallets a, wallets b
		WHERE a.user_id = (SELECT id FROM users WHERE full_name = 'Alice')
		AND b.user_id = (SELECT id FROM users WHERE full_name = 'Bob') RETURNING id`, key)
	if err != nil {
		t.Fatal(err)
	}
	migrate(t, db, "000002_create-idempotency-keys.up.sql")
	rec := post(t.Context(), transferRouter(db), token(t, db, "alice@example.com"), key, payload)
	if rec.Code != 201 || rec.Header().Get("Idempotency-Replayed") != "true" || !strings.Contains(rec.Body.String(), id) {
		t.Fatalf("legacy replay failed: %d %s", rec.Code, rec.Body)
	}
	migrate(t, db, "000002_create-idempotency-keys.down.sql")
	var restored string
	if err := db.Get(&restored, "SELECT idempotency_key FROM transactions WHERE id = $1", id); err != nil || key != restored {
		t.Fatalf("legacy key not restored: %q, %v", restored, err)
	}
}
