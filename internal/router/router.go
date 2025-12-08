package router

import (
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"

	"my-project/internal/handler"
	"my-project/internal/middleware"
	"my-project/pkg/response"
)

// Router wraps gin.Engine
type Router struct {
	engine *gin.Engine
	logger *zap.Logger
}

// NewRouter creates a new Router
func NewRouter(logger *zap.Logger, debug bool) *Router {
	if !debug {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	return &Router{
		engine: engine,
		logger: logger,
	}
}

// Setup sets up all routes and middleware
func (r *Router) Setup(userHandler *handler.UserHandler) {
	// Global middleware
	r.engine.Use(middleware.RequestID())
	r.engine.Use(middleware.Logger(r.logger))
	r.engine.Use(middleware.Recovery(r.logger))
	r.engine.Use(middleware.CORS())

	// Swagger documentation
	r.engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// Health check
	// @Summary      Health check
	// @Description  Check if the service is healthy
	// @Tags         System
	// @Produce      json
	// @Success      200  {object}  response.Response{data=map[string]string}  "Service is healthy"
	// @Router       /health [get]
	r.engine.GET("/health", func(c *gin.Context) {
		response.Success(c, gin.H{
			"status": "ok",
		})
	})

	// API v1
	v1 := r.engine.Group("/api/v1")
	{
		// User routes
		users := v1.Group("/users")
		{
			users.POST("", userHandler.Create)
			users.GET("", userHandler.List)
			users.GET("/:id", userHandler.GetByID)
			users.PUT("/:id", userHandler.Update)
			users.DELETE("/:id", userHandler.Delete)
		}
	}
}

// Engine returns the gin.Engine
func (r *Router) Engine() *gin.Engine {
	return r.engine
}
