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
	"my-project/internal/service"
)

// App contains all application dependencies
type App struct {
	Config *config.Config
	Logger *zap.Logger
	DB     *gorm.DB
	Redis  *redis.Client
	Router *router.Router

	// Services
	AuthService *service.AuthService

	// Handlers
	AuthHandler    *handler.AuthHandler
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
	authService *service.AuthService,
	authHandler *handler.AuthHandler,
	userHandler *handler.UserHandler,
	productHandler *handler.ProductHandler,
	orderHandler *handler.OrderHandler,
	locker *lock.Locker,
	idempotentHandler *idempotent.Handler,
	rateLimiter *ratelimit.Limiter,
) *App {
	// Create router with JWT secret
	r := router.NewRouter(logger, cfg.App.Debug, cfg.JWT.Secret)
	r.Setup(authHandler, userHandler, productHandler, orderHandler, rateLimiter)

	return &App{
		Config:         cfg,
		Logger:         logger,
		DB:             db,
		Redis:          redisClient,
		Router:         r,
		AuthService:    authService,
		AuthHandler:    authHandler,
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
