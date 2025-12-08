package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"

	apperrors "my-project/pkg/errors"
	"my-project/pkg/response"
)

// ===== 日志中间件 =====

// Logger 请求日志中间件
func Logger(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		// 处理请求
		c.Next()

		// 记录日志
		latency := time.Since(start)
		status := c.Writer.Status()

		fields := []zap.Field{
			zap.Int("status", status),
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.String("query", query),
			zap.String("ip", c.ClientIP()),
			zap.String("user-agent", c.Request.UserAgent()),
			zap.Duration("latency", latency),
		}

		// 添加请求ID
		if requestID, exists := c.Get("request_id"); exists {
			fields = append(fields, zap.String("request_id", requestID.(string)))
		}

		// 添加用户ID（如果已认证）
		if userID, exists := c.Get("user_id"); exists {
			fields = append(fields, zap.Uint("user_id", userID.(uint)))
		}

		if len(c.Errors) > 0 {
			fields = append(fields, zap.String("errors", c.Errors.String()))
		}

		switch {
		case status >= http.StatusInternalServerError:
			logger.Error("server error", fields...)
		case status >= http.StatusBadRequest:
			logger.Warn("client error", fields...)
		default:
			logger.Info("request", fields...)
		}
	}
}

// ===== 恢复中间件 =====

// Recovery panic恢复中间件
func Recovery(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				// 记录堆栈信息
				logger.Error("panic recovered",
					zap.Any("error", err),
					zap.String("stack", string(debug.Stack())),
				)

				response.Error(c, http.StatusInternalServerError, "Internal Server Error")
				c.Abort()
			}
		}()
		c.Next()
	}
}

// ===== CORS中间件 =====

// CORSConfig CORS配置
type CORSConfig struct {
	AllowOrigins     []string
	AllowMethods     []string
	AllowHeaders     []string
	ExposeHeaders    []string
	AllowCredentials bool
	MaxAge           time.Duration
}

// DefaultCORSConfig 默认CORS配置
func DefaultCORSConfig() CORSConfig {
	return CORSConfig{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Request-ID", "X-Idempotency-Key"},
		ExposeHeaders:    []string{"Content-Length", "X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
}

// CORS 跨域中间件
func CORS() gin.HandlerFunc {
	return CORSWithConfig(DefaultCORSConfig())
}

// CORSWithConfig 带配置的跨域中间件
func CORSWithConfig(config CORSConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")

		// 检查origin是否允许
		allowOrigin := "*"
		if len(config.AllowOrigins) > 0 && config.AllowOrigins[0] != "*" {
			for _, o := range config.AllowOrigins {
				if o == origin {
					allowOrigin = origin
					break
				}
			}
		}

		c.Header("Access-Control-Allow-Origin", allowOrigin)
		c.Header("Access-Control-Allow-Methods", strings.Join(config.AllowMethods, ", "))
		c.Header("Access-Control-Allow-Headers", strings.Join(config.AllowHeaders, ", "))
		c.Header("Access-Control-Expose-Headers", strings.Join(config.ExposeHeaders, ", "))

		if config.AllowCredentials {
			c.Header("Access-Control-Allow-Credentials", "true")
		}

		if config.MaxAge > 0 {
			c.Header("Access-Control-Max-Age", string(rune(int(config.MaxAge.Seconds()))))
		}

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// ===== 请求ID中间件 =====

// RequestID 请求ID中间件
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = generateRequestID()
		}
		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)
		c.Next()
	}
}

// generateRequestID 生成请求ID
func generateRequestID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

// ===== JWT认证中间件 =====

// JWTConfig JWT配置
type JWTConfig struct {
	Secret        []byte
	SigningMethod jwt.SigningMethod
	TokenLookup   string // 默认: "header:Authorization"
	TokenPrefix   string // 默认: "Bearer"
	ContextKey    string // 默认: "user"
}

// DefaultJWTConfig 默认JWT配置
func DefaultJWTConfig(secret string) JWTConfig {
	return JWTConfig{
		Secret:        []byte(secret),
		SigningMethod: jwt.SigningMethodHS256,
		TokenLookup:   "header:Authorization",
		TokenPrefix:   "Bearer",
		ContextKey:    "user",
	}
}

// JWTClaims JWT声明
type JWTClaims struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// JWTAuth JWT认证中间件
func JWTAuth(secret string) gin.HandlerFunc {
	return JWTAuthWithConfig(DefaultJWTConfig(secret))
}

// JWTAuthWithConfig 带配置的JWT认证中间件
func JWTAuthWithConfig(config JWTConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 提取Token
		tokenString := extractToken(c, config)
		if tokenString == "" {
			response.ErrorWithCode(c, http.StatusUnauthorized, apperrors.CodeUnauthorized, "missing authorization token")
			c.Abort()
			return
		}

		// 解析Token
		token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
			// 验证签名方法
			if token.Method != config.SigningMethod {
				return nil, jwt.ErrSignatureInvalid
			}
			return config.Secret, nil
		})

		if err != nil {
			response.ErrorWithCode(c, http.StatusUnauthorized, apperrors.CodeUnauthorized, "invalid or expired token")
			c.Abort()
			return
		}

		// 验证Claims
		if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
			// 将用户信息存入Context
			c.Set(config.ContextKey, claims)
			c.Set("user_id", claims.UserID)
			c.Set("username", claims.Username)
			c.Next()
		} else {
			response.ErrorWithCode(c, http.StatusUnauthorized, apperrors.CodeUnauthorized, "invalid token claims")
			c.Abort()
			return
		}
	}
}

// extractToken 从请求中提取Token
func extractToken(c *gin.Context, config JWTConfig) string {
	parts := strings.Split(config.TokenLookup, ":")
	if len(parts) != 2 {
		return ""
	}

	switch parts[0] {
	case "header":
		auth := c.GetHeader(parts[1])
		if auth == "" {
			return ""
		}
		if config.TokenPrefix != "" {
			prefix := config.TokenPrefix + " "
			if strings.HasPrefix(auth, prefix) {
				return auth[len(prefix):]
			}
			return ""
		}
		return auth
	case "query":
		return c.Query(parts[1])
	case "cookie":
		cookie, err := c.Cookie(parts[1])
		if err != nil {
			return ""
		}
		return cookie
	}
	return ""
}

// JWTOptional 可选的JWT认证中间件（不强制要求认证）
func JWTOptional(secret string) gin.HandlerFunc {
	config := DefaultJWTConfig(secret)
	return func(c *gin.Context) {
		// 提取Token
		tokenString := extractToken(c, config)
		if tokenString == "" {
			c.Next()
			return
		}

		// 解析Token
		token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
			if token.Method != config.SigningMethod {
				return nil, jwt.ErrSignatureInvalid
			}
			return config.Secret, nil
		})

		if err == nil {
			if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
				c.Set(config.ContextKey, claims)
				c.Set("user_id", claims.UserID)
				c.Set("username", claims.Username)
			}
		}

		c.Next()
	}
}

// ===== 用户上下文辅助函数 =====

// GetUserID 从上下文获取用户ID
func GetUserID(c *gin.Context) (uint, bool) {
	userID, exists := c.Get("user_id")
	if !exists {
		return 0, false
	}
	id, ok := userID.(uint)
	return id, ok
}

// GetUsername 从上下文获取用户名
func GetUsername(c *gin.Context) (string, bool) {
	username, exists := c.Get("username")
	if !exists {
		return "", false
	}
	name, ok := username.(string)
	return name, ok
}

// GetJWTClaims 从上下文获取JWT Claims
func GetJWTClaims(c *gin.Context) (*JWTClaims, bool) {
	claims, exists := c.Get("user")
	if !exists {
		return nil, false
	}
	jwtClaims, ok := claims.(*JWTClaims)
	return jwtClaims, ok
}

// MustGetUserID 从上下文获取用户ID（如果不存在则panic）
func MustGetUserID(c *gin.Context) uint {
	userID, ok := GetUserID(c)
	if !ok {
		panic("user_id not found in context")
	}
	return userID
}

// ===== 简单内存限流中间件 =====

// RateLimit 简单内存限流中间件（生产环境建议使用Redis）
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	type client struct {
		count    int
		lastSeen time.Time
	}
	clients := make(map[string]*client)

	return func(c *gin.Context) {
		ip := c.ClientIP()

		cl, exists := clients[ip]
		if !exists {
			clients[ip] = &client{count: 1, lastSeen: time.Now()}
			c.Next()
			return
		}

		if time.Since(cl.lastSeen) > window {
			cl.count = 1
			cl.lastSeen = time.Now()
			c.Next()
			return
		}

		if cl.count >= limit {
			response.Error(c, http.StatusTooManyRequests, "Rate limit exceeded")
			c.Abort()
			return
		}

		cl.count++
		c.Next()
	}
}

// ===== 管理员权限中间件 =====

// AdminOnly 仅管理员访问中间件
func AdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := GetJWTClaims(c)
		if !ok {
			response.ErrorWithCode(c, http.StatusUnauthorized, apperrors.CodeUnauthorized, "unauthorized")
			c.Abort()
			return
		}

		// 这里可以根据业务需求判断是否是管理员
		// 例如检查用户角色或特定权限
		// 目前简单判断用户ID是否为1（假设ID=1是管理员）
		if claims.UserID != 1 {
			response.ErrorWithCode(c, http.StatusForbidden, apperrors.CodeForbidden, "admin access required")
			c.Abort()
			return
		}

		c.Next()
	}
}

// ===== 资源所有者验证中间件 =====

// ResourceOwner 资源所有者验证中间件
// userIDGetter: 从context获取资源所有者ID的函数
func ResourceOwner(userIDGetter func(*gin.Context) uint) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, ok := GetUserID(c)
		if !ok {
			response.ErrorWithCode(c, http.StatusUnauthorized, apperrors.CodeUnauthorized, "unauthorized")
			c.Abort()
			return
		}

		resourceOwnerID := userIDGetter(c)
		if resourceOwnerID != currentUserID {
			response.ErrorWithCode(c, http.StatusForbidden, apperrors.CodeForbidden, "access denied")
			c.Abort()
			return
		}

		c.Next()
	}
}
