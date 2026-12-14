package database

import (
	"database/sql"
	"log"
	"time"
	
	_ "github.com/go-sql-driver/mysql"
)

func ConnectionWithRetry(dsn string) (*sql.DB, error) {
	var db *sql.DB
	var err error
	maxRetries := 5
	backoff := 2 * time.Second
	
	for i := 1; i <= maxRetries; i++ {
		log.Printf("Connecting to database (Attempt %d/%d...)\n", i, maxRetries)
		db, err = sql.Open("mysql", dsn)
		if err == nil {
			// do ping for make sure connection is alive
			err = db.Ping()
			if err == nil {
				log.Println("Succenfully connected to database")
				
				// setup connection pool properties
				db.SetMaxOpenConns(25)
				db.SetMaxIdleConns(25)
				db.SetConnMaxLifetime(5 * time.Minute)
				db.SetConnMaxIdleTime(2 * time.Second)
				return db, nil
			}
		}
		
		log.Println("Database connection failed: %v. Retrying in %v...", err, backoff)
		time.Sleep(backoff)
		
		// double backoff'
		backoff *= 2
	}
	
	return nil, err
}
