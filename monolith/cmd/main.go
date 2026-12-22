package main

import (
	"context"
	"os"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/config"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/database"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/cache"
	keyRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/repository"
	keyService "github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/service"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/worker"
	ledgerRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/ledger/repository"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/middleware"
	txHandler "github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/handler"
	txRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/repository"
	txService "github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/service"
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
	walletRepo := wRepo.NewPgWalletRepository(db)
	ledger := ledgerRepo.NewPgLedgerRepository(db)

	userService := uService.NewUserService(db, userRepo, walletRepo)
	walletService := wService.NewWalletService(walletRepo)
	var responseCache keyService.Cache
	if cfg.RedisURL != "" {
		redisCache, err := cache.NewRedis(cfg.RedisURL)
		if err != nil {
			logger.Log.Warn("Invalid REDIS_URL; continuing without idempotency cache")
		} else {
			defer redisCache.Close()
			responseCache = redisCache
		}
	}
	keys := keyService.New(keyRepo.PgRepository{}, responseCache)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go worker.Cleanup(ctx, db)
	transfers := txService.NewTransactionService(db, &txRepo.PgTransactionRepository{}, userRepo, walletRepo, ledger, keys)

	userHandler := uHandler.NewUserHandler(userService)
	walletHandler := wHandler.NewWalletHander(walletService)
	transactionHandler := txHandler.NewTransactionHandler(transfers)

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
			protected.POST("/transactions/transfer", transactionHandler.Transfer)
		}
	}

	// start server
	logger.Log.Info("Server running on port 8080")
	if err := r.Run(":8080"); err != nil {
		logger.Log.Error("Server failed to run", "error", err)
	}
}
