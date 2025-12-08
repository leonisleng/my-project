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
	engine    *gin.Engine
	logger    *zap.Logger
	jwtSecret string
}

// NewRouter creates a new Router
func NewRouter(logger *zap.Logger, debug bool, jwtSecret string) *Router {
	if !debug {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	return &Router{
		engine:    engine,
		logger:    logger,
		jwtSecret: jwtSecret,
	}
}

// Setup sets up all routes and middleware
func (r *Router) Setup(
	authHandler *handler.AuthHandler,
	userHandler *handler.UserHandler,
	productHandler *handler.ProductHandler,
	orderHandler *handler.OrderHandler,
	rateLimiter *ratelimit.Limiter,
) {
	// 全局中间件
	r.engine.Use(middleware.RequestID())
	r.engine.Use(middleware.Logger(r.logger))
	r.engine.Use(middleware.Recovery(r.logger))
	r.engine.Use(middleware.CORS())

	// Swagger文档
	r.engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// 健康检查
	r.engine.GET("/health", func(c *gin.Context) {
		response.Success(c, gin.H{"status": "ok"})
	})

	// API v1
	v1 := r.engine.Group("/api/v1")

	// 全局限流 (每分钟100请求/IP)
	v1.Use(rateLimiter.Middleware())

	// 认证路由 (无需登录)
	r.setupAuthRoutes(v1, authHandler)

	// 公开路由 (无需登录)
	r.setupPublicRoutes(v1, userHandler, productHandler, orderHandler)

	// 需要认证的路由
	protected := v1.Group("")
	protected.Use(middleware.JWTAuth(r.jwtSecret))
	r.setupProtectedRoutes(protected, userHandler, productHandler, orderHandler, rateLimiter)
}

// setupAuthRoutes 设置认证相关路由
func (r *Router) setupAuthRoutes(rg *gin.RouterGroup, h *handler.AuthHandler) {
	auth := rg.Group("/auth")
	{
		// 公开接口
		auth.POST("/register", h.Register)
		auth.POST("/login", h.Login)

		// 需要认证的接口
		authProtected := auth.Group("")
		authProtected.Use(middleware.JWTAuth(r.jwtSecret))
		{
			authProtected.POST("/refresh", h.RefreshToken)
			authProtected.GET("/profile", h.GetProfile)
			authProtected.PUT("/profile", h.UpdateProfile)
			authProtected.PUT("/password", h.ChangePassword)
		}
	}
}

// setupPublicRoutes 设置公开路由（无需认证）
func (r *Router) setupPublicRoutes(
	rg *gin.RouterGroup,
	userHandler *handler.UserHandler,
	productHandler *handler.ProductHandler,
	orderHandler *handler.OrderHandler,
) {
	// 产品公开接口（只读）
	products := rg.Group("/products")
	{
		products.GET("", productHandler.List)
		products.GET("/:id", productHandler.GetByID)
		products.GET("/search", productHandler.Search)       // 条件查询
		products.GET("/active", productHandler.GetAllActive) // 获取所有上架产品
	}
}

// setupProtectedRoutes 设置需要认证的路由
func (r *Router) setupProtectedRoutes(
	rg *gin.RouterGroup,
	userHandler *handler.UserHandler,
	productHandler *handler.ProductHandler,
	orderHandler *handler.OrderHandler,
	rateLimiter *ratelimit.Limiter,
) {
	// 用户管理（需要管理员权限）
	r.setupUserRoutes(rg, userHandler)

	// 产品管理（需要管理员权限）
	r.setupProductAdminRoutes(rg, productHandler, rateLimiter)

	// 订单管理
	r.setupOrderRoutes(rg, orderHandler, rateLimiter)
}

// setupUserRoutes 设置用户相关路由（管理员）
func (r *Router) setupUserRoutes(rg *gin.RouterGroup, h *handler.UserHandler) {
	users := rg.Group("/users")
	// 可以添加管理员权限中间件
	// users.Use(middleware.AdminOnly())
	{
		users.POST("", h.Create)
		users.GET("", h.List)
		users.GET("/search", h.Search) // 条件查询
		users.GET("/:id", h.GetByID)
		users.PUT("/:id", h.Update)
		users.DELETE("/:id", h.Delete)
	}
}

// setupProductAdminRoutes 设置产品管理路由（管理员）
func (r *Router) setupProductAdminRoutes(rg *gin.RouterGroup, h *handler.ProductHandler, rateLimiter *ratelimit.Limiter) {
	products := rg.Group("/products")
	// 可以添加管理员权限中间件
	// products.Use(middleware.AdminOnly())
	{
		products.POST("", h.Create)
		products.PUT("/:id", h.Update)
		products.DELETE("/:id", h.Delete)

		// 库存操作（严格限流：每分钟10次/IP）
		stockGroup := products.Group("/:id/stock")
		stockGroup.Use(ratelimit.IPRateLimiter(rateLimiter.Client(), 10, time.Minute))
		{
			stockGroup.POST("/deduct", h.DeductStock)
			stockGroup.POST("/restore", h.RestoreStock)
		}
	}
}

// setupOrderRoutes 设置订单相关路由
func (r *Router) setupOrderRoutes(rg *gin.RouterGroup, h *handler.OrderHandler, rateLimiter *ratelimit.Limiter) {
	orders := rg.Group("/orders")
	{
		// 创建订单（严格限流：每分钟5次/IP）
		orders.POST("", ratelimit.IPRateLimiter(rateLimiter.Client(), 5, time.Minute), h.Create)

		orders.GET("", h.List)
		orders.GET("/search", h.Search)  // 条件查询
		orders.GET("/my", h.GetMyOrders) // 获取当前用户订单
		orders.GET("/:id", h.GetByID)
		orders.GET("/no/:order_no", h.GetByOrderNo)

		// 支付（严格限流）
		orders.POST("/:id/pay", ratelimit.IPRateLimiter(rateLimiter.Client(), 5, time.Minute), h.Pay)
		orders.POST("/:id/cancel", h.Cancel)
	}
}

// Engine returns the gin.Engine
func (r *Router) Engine() *gin.Engine {
	return r.engine
}
