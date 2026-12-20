package database

import (
	"time"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

func ConnectionWithRetry(dsn string) (*sqlx.DB, error) {
	var db *sqlx.DB
	var err error
	maxRetries := 5
	backoff := 2 * time.Second
	
	for i := 1; i <= maxRetries; i++ {
		logger.Log.Info("Connecting to database", "attempt", i, "max_attempts", maxRetries)
		db, err = sqlx.Open("pgx", dsn)
		if err == nil {
			// do ping for make sure connection is alive
			err = db.Ping()
			if err == nil {
				logger.Log.Info("Succenfully connected to database")
				
				// setup connection pool properties
				db.SetMaxOpenConns(25)
				db.SetMaxIdleConns(25)
				db.SetConnMaxLifetime(5 * time.Minute)
				db.SetConnMaxIdleTime(2 * time.Second)
				return db, nil
			}
			db.Close()
		}
		
		logger.Log.Info("Database connection failed", "error", err, "retry_after", backoff)
		time.Sleep(backoff)
		
		// double backoff'
		backoff *= 2
	}
	
	return nil, err
}
