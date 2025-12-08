package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	userv1 "my-project/api/proto/user/v1"
	"my-project/internal/config"
	"my-project/internal/repository"
	"my-project/internal/rpc"
	"my-project/internal/service"
)

var configPath = flag.String("config", "configs/config.yaml", "config file path")

func main() {
	flag.Parse()

	// 加载配置
	cfg, err := config.Load(*configPath)
	if err != nil {
		panic(fmt.Sprintf("failed to load config: %v", err))
	}

	// 初始化日志
	logger, _ := zap.NewProduction()
	if cfg.App.Debug {
		logger, _ = zap.NewDevelopment()
	}
	defer logger.Sync()

	// 初始化数据库
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN()), &gorm.Config{})
	if err != nil {
		logger.Fatal("failed to connect database", zap.Error(err))
	}

	// 初始化Redis
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr(),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})

	// 初始化服务
	userRepo := repository.NewUserRepository(db)
	userService := service.NewUserService(userRepo, redisClient, logger)

	// 创建gRPC服务器
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(loggingInterceptor(logger)),
	)

	// 注册服务
	userRPCServer := rpc.NewUserRPCServer(userService)
	userv1.RegisterUserServiceServer(grpcServer, userRPCServer)

	// 开启反射服务（方便调试）
	if cfg.App.Debug {
		reflection.Register(grpcServer)
	}

	// 监听端口
	port := cfg.App.Port + 1000 // RPC服务使用 HTTP端口+1000
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		logger.Fatal("failed to listen", zap.Error(err), zap.Int("port", port))
	}

	// 启动服务
	go func() {
		logger.Info("gRPC server starting", zap.Int("port", port))
		if err := grpcServer.Serve(listener); err != nil {
			logger.Fatal("failed to serve", zap.Error(err))
		}
	}()

	// 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down gRPC server...")
	grpcServer.GracefulStop()
	logger.Info("gRPC server stopped")
}

// loggingInterceptor gRPC日志拦截器
func loggingInterceptor(logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		logger.Debug("gRPC request",
			zap.String("method", info.FullMethod),
			zap.Any("request", req),
		)

		resp, err := handler(ctx, req)

		if err != nil {
			logger.Error("gRPC error",
				zap.String("method", info.FullMethod),
				zap.Error(err),
			)
		}

		return resp, err
	}
}
