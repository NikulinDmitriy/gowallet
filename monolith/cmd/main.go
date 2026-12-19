package main

import (
	"github.com/DmitriyNikulin/gowallet/monolith/internal/config"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/database"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/middleware"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/handler"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/service"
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
		logger.Log.Error("Critical error: Could not connect to database after retries: %v", err)
	}
	defer db.Close()
	
	logger.Log.Info("Application succesfully initialized...")
	
	// 1. initiate layer
	userRepo := repository.NewPgRepository(db)
	userService := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)
	
	// 2. Setup gin router
	r := gin.Default()
	r.Use(middleware.ErrorHandler())
	
	v1 := r.Group("/api/v1")
	{
		// Public routes
		v1.POST("/users/register", userHandler.Register)
		v1.POST("/users/login", userHandler.Login)
		v1.POST("/users", userHandler.Register)
		v1.GET("/users/:id", userHandler.GetProfile)
		v1.PUT("/users/:id", userHandler.UpdateProfile)
		
		// Protected routes (requires valid JWT token)
		protected := v1.Group("")
		protected.Use(middleware.AuthMiddleware())
		{
			protected.GET("/users/me", userHandler.GetProfileMe)
		}
	}
	
	// start server
	logger.Log.Info("Server running on port 8080")
	if err := r.Run(":8080"); err != nil {
		logger.Log.Error("Server failed to run", "error", err)
	}
}
