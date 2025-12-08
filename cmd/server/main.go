package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"my-project/internal/cache"
	"my-project/internal/config"
	"my-project/internal/database"
	"my-project/internal/handler"
	"my-project/internal/logger"
	"my-project/internal/model"
	"my-project/internal/mq"
	"my-project/internal/repository"
	"my-project/internal/router"
	"my-project/internal/service"

	_ "my-project/docs" // Swagger docs
)

var configPath string

// @title           My Project API
// @version         1.0
// @description     A RESTful API server built with Gin, GORM, Redis and Kafka.
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.url    http://www.example.com/support
// @contact.email  support@example.com

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /

// @securityDefinitions.apikey  BearerAuth
// @in                          header
// @name                        Authorization
// @description                 Type "Bearer" followed by a space and JWT token.

func init() {
	flag.StringVar(&configPath, "config", "configs/config.yaml", "path to config file")
}

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Printf("failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	zapLogger, err := logger.Init(&cfg.Log)
	if err != nil {
		fmt.Printf("failed to init logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	zapLogger.Info("starting application",
		zap.String("app", cfg.App.Name),
		zap.String("env", cfg.App.Env),
	)

	// Initialize database
	db, err := database.Init(&cfg.Database, zapLogger)
	if err != nil {
		zapLogger.Fatal("failed to init database", zap.Error(err))
	}
	defer database.Close()

	// Auto migrate
	if err := db.AutoMigrate(&model.User{}); err != nil {
		zapLogger.Fatal("failed to migrate database", zap.Error(err))
	}

	// Initialize Redis
	_, err = cache.Init(&cfg.Redis)
	if err != nil {
		zapLogger.Fatal("failed to init redis", zap.Error(err))
	}
	defer cache.Close()

	// Initialize Kafka producer
	_, err = mq.InitProducer(&cfg.Kafka, zapLogger)
	if err != nil {
		zapLogger.Warn("failed to init kafka producer", zap.Error(err))
		// Kafka 连接失败不强制退出，允许在没有 Kafka 的环境下运行
	}
	defer func() {
		if producer := mq.GetProducer(); producer != nil {
			producer.Close()
		}
	}()

	// Initialize dependencies
	userRepo := repository.NewUserRepository(db)
	userCache := cache.NewCache("user")
	userService := service.NewUserService(userRepo, userCache, zapLogger)
	userHandler := handler.NewUserHandler(userService)

	// Initialize router
	r := router.NewRouter(zapLogger, cfg.App.Debug)
	r.Setup(userHandler)

	// Create HTTP server
	srv := &http.Server{
		Addr:           fmt.Sprintf(":%d", cfg.App.Port),
		Handler:        r.Engine(),
		ReadTimeout:    cfg.Server.ReadTimeout,
		WriteTimeout:   cfg.Server.WriteTimeout,
		MaxHeaderBytes: cfg.Server.MaxHeaderBytes,
	}

	// Start server in goroutine
	go func() {
		zapLogger.Info("server starting",
			zap.Int("port", cfg.App.Port),
			zap.String("swagger", fmt.Sprintf("http://localhost:%d/swagger/index.html", cfg.App.Port)),
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			zapLogger.Fatal("failed to start server", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	zapLogger.Info("shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		zapLogger.Fatal("server forced to shutdown", zap.Error(err))
	}

	zapLogger.Info("server exited")
}
