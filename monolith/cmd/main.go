package main

import (
	"os"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/config"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/database"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/middleware"
	uHandler "github.com/DmitriyNikulin/gowallet/monolith/internal/user/handler"
	uRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
	uService "github.com/DmitriyNikulin/gowallet/monolith/internal/user/service"
	wHandler "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/handler"
	wRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/repository"
	wService "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/service"
	"github.com/gin-gonic/gin"
)

func main() {
	// initialize the log
	logger.InitLogger()
	logger.Log.Info("Startup Monolith wallet application")
	
	// 1. load configuration
	cfg := config.LoadConfig()
	
	// 2. connect to database with retry
	db, err := database.ConnectionWithRetry(cfg.DBDSN)
	if err != nil {
		logger.Log.Error("Critical error: Could not connect to database after retries.", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	
	logger.Log.Info("Application succesfully initialized...")
	
	// 1. initiate layer
	userRepo := uRepo.NewPgRepository(db)
	wallerRepo := wRepo.NewPgWalletRepository(db)
	
	userService := uService.NewUserService(db, userRepo, wallerRepo)
	walletService := wService.NewWalletService(wallerRepo)
	
	userHandler := uHandler.NewUserHandler(userService)
	walletHandler := wHandler.NewWalletHander(walletService)
	
	// 2. Setup gin router
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.ErrorHandler())
	
	v1 := r.Group("/api/v1")
	{
		// Public routes
		v1.POST("/users/register", userHandler.Register)
		v1.POST("/users/login", userHandler.Login)
		//v1.POST("/users", userHandler.Register)
		//v1.GET("/users/:id", userHandler.GetProfile)
		//v1.PUT("/users/:id", userHandler.UpdateProfile)
		
		// Protected routes (requires valid JWT token)
		protected := v1.Group("")
		protected.Use(middleware.AuthMiddleware())
		{
			protected.GET("/users/me", userHandler.GetProfileMe)
			protected.GET("/wallets/me", walletHandler.GetMyWallet)
		}
	}
	
	// start server
	logger.Log.Info("Server running on port 8080")
	if err := r.Run(":8080"); err != nil {
		logger.Log.Error("Server failed to run", "error", err)
	}
}
