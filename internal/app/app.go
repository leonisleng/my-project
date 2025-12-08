package app

import (
	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"my-project/internal/config"
	"my-project/internal/handler"
	"my-project/internal/router"
)

// App contains all application dependencies
type App struct {
	Config      *config.Config
	Logger      *zap.Logger
	DB          *gorm.DB
	Redis       *redis.Client
	Router      *router.Router
	UserHandler *handler.UserHandler
}

// NewApp creates a new App instance
func NewApp(
	cfg *config.Config,
	logger *zap.Logger,
	db *gorm.DB,
	redisClient *redis.Client,
	userHandler *handler.UserHandler,
) *App {
	// Create router
	r := router.NewRouter(logger, cfg.App.Debug)
	r.Setup(userHandler)

	return &App{
		Config:      cfg,
		Logger:      logger,
		DB:          db,
		Redis:       redisClient,
		Router:      r,
		UserHandler: userHandler,
	}
}

// Close gracefully closes all connections
func (a *App) Close() {
	if a.DB != nil {
		if sqlDB, err := a.DB.DB(); err == nil {
			sqlDB.Close()
		}
	}
	if a.Redis != nil {
		a.Redis.Close()
	}
	if a.Logger != nil {
		a.Logger.Sync()
	}
}
