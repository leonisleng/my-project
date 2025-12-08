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

	"my-project/internal/app"
	"my-project/internal/config"
	"my-project/internal/model"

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

	// Initialize application with Wire
	application, err := app.InitApp(cfg)
	if err != nil {
		fmt.Printf("failed to initialize application: %v\n", err)
		os.Exit(1)
	}
	defer application.Close()

	application.Logger.Info("starting application",
		zap.String("app", cfg.App.Name),
		zap.String("env", cfg.App.Env),
	)

	// Auto migrate
	if err := application.DB.AutoMigrate(&model.User{}); err != nil {
		application.Logger.Fatal("failed to migrate database", zap.Error(err))
	}

	// Create HTTP server
	srv := &http.Server{
		Addr:           fmt.Sprintf(":%d", cfg.App.Port),
		Handler:        application.Router.Engine(),
		ReadTimeout:    cfg.Server.ReadTimeout,
		WriteTimeout:   cfg.Server.WriteTimeout,
		MaxHeaderBytes: cfg.Server.MaxHeaderBytes,
	}

	// Start server in goroutine
	go func() {
		application.Logger.Info("server starting",
			zap.Int("port", cfg.App.Port),
			zap.String("swagger", fmt.Sprintf("http://localhost:%d/swagger/index.html", cfg.App.Port)),
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			application.Logger.Fatal("failed to start server", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	application.Logger.Info("shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		application.Logger.Fatal("server forced to shutdown", zap.Error(err))
	}

	application.Logger.Info("server exited")
}
