package provider

import (
	"time"

	"github.com/google/wire"
	"go.uber.org/zap"

	"my-project/internal/config"
	"my-project/internal/handler"
	"my-project/internal/repository"
	"my-project/internal/service"
)

// InfraSet provides infrastructure dependencies (database, redis, logger)
var InfraSet = wire.NewSet(
	NewLogger,
	NewDatabase,
	NewRedis,
)

// ConcurrencySet provides concurrency control dependencies (lock, idempotent, rate limiter)
var ConcurrencySet = wire.NewSet(
	NewLocker,
	NewIdempotentHandler,
	NewRateLimiter,
)

// UserSet provides user module dependencies
var UserSet = wire.NewSet(
	repository.NewUserRepository,
	service.NewUserService,
	handler.NewUserHandler,
)

// ProductSet provides product module dependencies
var ProductSet = wire.NewSet(
	service.NewProductService,
	handler.NewProductHandler,
)

// OrderSet provides order module dependencies
var OrderSet = wire.NewSet(
	service.NewOrderService,
	handler.NewOrderHandler,
)

// AuthSet provides authentication module dependencies
var AuthSet = wire.NewSet(
	NewAuthService,
	handler.NewAuthHandler,
)

// NewAuthService creates a new AuthService with config
func NewAuthService(cfg *config.Config, userService *service.UserService, logger *zap.Logger) *service.AuthService {
	jwtSecret := cfg.JWT.Secret
	jwtExpiry := cfg.JWT.Expiry
	if jwtExpiry == 0 {
		jwtExpiry = 24 * time.Hour
	}
	return service.NewAuthService(userService, jwtSecret, jwtExpiry, logger)
}
