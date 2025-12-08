package provider

import (
	"github.com/google/wire"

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
