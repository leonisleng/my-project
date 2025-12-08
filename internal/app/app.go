package app

import (
	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"my-project/internal/config"
	"my-project/internal/handler"
	"my-project/internal/idempotent"
	"my-project/internal/lock"
	"my-project/internal/ratelimit"
	"my-project/internal/router"
)

// App contains all application dependencies
type App struct {
	Config *config.Config
	Logger *zap.Logger
	DB     *gorm.DB
	Redis  *redis.Client
	Router *router.Router

	// Handlers
	UserHandler    *handler.UserHandler
	ProductHandler *handler.ProductHandler
	OrderHandler   *handler.OrderHandler

	// Concurrency control
	Locker      *lock.Locker
	Idempotent  *idempotent.Handler
	RateLimiter *ratelimit.Limiter
}

// NewApp creates a new App instance
func NewApp(
	cfg *config.Config,
	logger *zap.Logger,
	db *gorm.DB,
	redisClient *redis.Client,
	userHandler *handler.UserHandler,
	productHandler *handler.ProductHandler,
	orderHandler *handler.OrderHandler,
	locker *lock.Locker,
	idempotentHandler *idempotent.Handler,
	rateLimiter *ratelimit.Limiter,
) *App {
	// Create router
	r := router.NewRouter(logger, cfg.App.Debug)
	r.Setup(userHandler, productHandler, orderHandler, rateLimiter)

	return &App{
		Config:         cfg,
		Logger:         logger,
		DB:             db,
		Redis:          redisClient,
		Router:         r,
		UserHandler:    userHandler,
		ProductHandler: productHandler,
		OrderHandler:   orderHandler,
		Locker:         locker,
		Idempotent:     idempotentHandler,
		RateLimiter:    rateLimiter,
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
