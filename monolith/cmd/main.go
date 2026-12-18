package main

import (
	"log"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/config"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/database"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/handler"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/service"
	"github.com/gin-gonic/gin"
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
	
	// 1. initiate layer
	userRepo := repository.NewMySQLRepository(db)
	userService := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)
	
	// 2. Setup gin router
	
	r := gin.Default()
	
	// routes
	r.POST("/api/v1/users", userHandler.Register)
	r.GET("/api/v1/users/:id", userHandler.GetProfile)
	r.PUT("/api/v1/users/:id", userHandler.UpdateProfile)
	
	// start server
	log.Println("Server running on port 8080")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("Server failed to run: %w\n", err)
	}
}
