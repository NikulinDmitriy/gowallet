package main

import (
	"log"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/config"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/database"
)

func main() {
	log.Println("Starting monolith application")
	
	// 1. load configuration
	cfg := config.LoadConfig()
	
	// 2. connect to database with retry
	db, err := database.ConnectionWithRetry(cfg.DBDSN)
	if err != nil {
		log.Fatalf("Critical error: Could not connect to database after retries: %v", err)
	}
	defer db.Close()
	
	log.Println("Application succesfully initialized...")
}
