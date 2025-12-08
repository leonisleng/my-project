package provider

import (
	"github.com/google/wire"

	"my-project/internal/handler"
	"my-project/internal/repository"
	"my-project/internal/service"
)

// InfraSet provides infrastructure dependencies (database, redis, logger, kafka)
var InfraSet = wire.NewSet(
	NewLogger,
	NewDatabase,
	NewRedis,
)

// UserSet provides user module dependencies
var UserSet = wire.NewSet(
	repository.NewUserRepository,
	NewUserCache,
	service.NewUserService,
	handler.NewUserHandler,
)

// 以后新增模块只需要添加对应的 Set
// var OrderSet = wire.NewSet(
// 	repository.NewOrderRepository,
// 	service.NewOrderService,
// 	handler.NewOrderHandler,
// )
