package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/repository"
	"github.com/jmoiron/sqlx"
)

// Cleanup runs at startup and every 15 minutes. Expiry is enforced on the
// request path even when cleanup is delayed or another worker holds a lock.
func Cleanup(ctx context.Context, db *sqlx.DB) {
	const batchSize = 1000
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil {
			n, err := repository.DeleteExpired(ctx, db, batchSize)
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "idempotency cleanup failed", "error", err)
				}
				break
			}
			if n < batchSize {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
