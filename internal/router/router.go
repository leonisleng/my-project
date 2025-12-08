package router

import (
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"

	"my-project/internal/handler"
	"my-project/internal/middleware"
	"my-project/internal/ratelimit"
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
func (r *Router) Setup(
	userHandler *handler.UserHandler,
	productHandler *handler.ProductHandler,
	orderHandler *handler.OrderHandler,
	rateLimiter *ratelimit.Limiter,
) {
	// Global middleware
	r.engine.Use(middleware.RequestID())
	r.engine.Use(middleware.Logger(r.logger))
	r.engine.Use(middleware.Recovery(r.logger))
	r.engine.Use(middleware.CORS())

	// Swagger documentation
	r.engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// Health check
	r.engine.GET("/health", func(c *gin.Context) {
		response.Success(c, gin.H{"status": "ok"})
	})

	// API v1
	v1 := r.engine.Group("/api/v1")

	// Apply global rate limiting (100 requests per minute per IP)
	v1.Use(rateLimiter.Middleware())

	// User routes
	r.setupUserRoutes(v1, userHandler)

	// Product routes
	r.setupProductRoutes(v1, productHandler, rateLimiter)

	// Order routes
	r.setupOrderRoutes(v1, orderHandler, rateLimiter)
}

// setupUserRoutes sets up user-related routes
func (r *Router) setupUserRoutes(rg *gin.RouterGroup, h *handler.UserHandler) {
	users := rg.Group("/users")
	{
		users.POST("", h.Create)
		users.GET("", h.List)
		users.GET("/:id", h.GetByID)
		users.PUT("/:id", h.Update)
		users.DELETE("/:id", h.Delete)
	}
}

// setupProductRoutes sets up product-related routes
func (r *Router) setupProductRoutes(rg *gin.RouterGroup, h *handler.ProductHandler, rateLimiter *ratelimit.Limiter) {
	products := rg.Group("/products")
	{
		products.POST("", h.Create)
		products.GET("", h.List)
		products.GET("/:id", h.GetByID)
		products.PUT("/:id", h.Update)
		products.DELETE("/:id", h.Delete)

		// Stock operations with stricter rate limiting (10 requests per minute per IP)
		stockGroup := products.Group("/:id/stock")
		stockGroup.Use(ratelimit.IPRateLimiter(rateLimiter.Client(), 10, time.Minute))
		{
			stockGroup.POST("/deduct", h.DeductStock)
			stockGroup.POST("/restore", h.RestoreStock)
		}
	}
}

// setupOrderRoutes sets up order-related routes
func (r *Router) setupOrderRoutes(rg *gin.RouterGroup, h *handler.OrderHandler, rateLimiter *ratelimit.Limiter) {
	orders := rg.Group("/orders")
	{
		// Create order with stricter rate limiting (5 requests per minute per IP)
		orders.POST("", ratelimit.IPRateLimiter(rateLimiter.Client(), 5, time.Minute), h.Create)

		orders.GET("", h.List)
		orders.GET("/:id", h.GetByID)
		orders.GET("/no/:order_no", h.GetByOrderNo)

		// Pay with stricter rate limiting
		orders.POST("/:id/pay", ratelimit.IPRateLimiter(rateLimiter.Client(), 5, time.Minute), h.Pay)
		orders.POST("/:id/cancel", h.Cancel)
	}
}

// Engine returns the gin.Engine
func (r *Router) Engine() *gin.Engine {
	return r.engine
}
