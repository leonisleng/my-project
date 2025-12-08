package service

import (
	"context"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"

	"my-project/internal/model"
	apperrors "my-project/pkg/errors"
)

// AuthService 认证服务
type AuthService struct {
	userService *UserService
	jwtSecret   []byte
	jwtExpiry   time.Duration
	logger      *zap.Logger
}

// NewAuthService 创建认证服务
func NewAuthService(userService *UserService, jwtSecret string, jwtExpiry time.Duration, logger *zap.Logger) *AuthService {
	return &AuthService{
		userService: userService,
		jwtSecret:   []byte(jwtSecret),
		jwtExpiry:   jwtExpiry,
		logger:      logger,
	}
}

// JWTClaims JWT声明
type JWTClaims struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// Login 用户登录
func (s *AuthService) Login(ctx context.Context, req *LoginRequest) (*LoginResponse, error) {
	// 验证用户名密码
	user, err := s.userService.ValidatePassword(ctx, req.Username, req.Password)
	if err != nil {
		return nil, err
	}

	// 生成JWT Token
	token, expiresAt, err := s.generateToken(user)
	if err != nil {
		s.logger.Error("failed to generate token", zap.Error(err))
		return nil, apperrors.ErrInternalError
	}

	s.logger.Info("user logged in", zap.Uint("user_id", user.ID), zap.String("username", user.Username))

	return &LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User:      toUserResponse(user),
	}, nil
}

// generateToken 生成JWT Token
func (s *AuthService) generateToken(user *model.User) (string, int64, error) {
	expiresAt := time.Now().Add(s.jwtExpiry)

	claims := JWTClaims{
		UserID:   user.ID,
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "my-project",
			Subject:   user.Username,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", 0, err
	}

	return tokenString, expiresAt.Unix(), nil
}

// ValidateToken 验证JWT Token
func (s *AuthService) ValidateToken(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
		// 验证签名方法
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, apperrors.NewWithHTTP(apperrors.CodeUnauthorized, 401, "invalid token")
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, apperrors.NewWithHTTP(apperrors.CodeUnauthorized, 401, "invalid token")
	}

	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, apperrors.NewWithHTTP(apperrors.CodeUnauthorized, 401, "invalid token")
}

// RefreshToken 刷新Token
func (s *AuthService) RefreshToken(ctx context.Context, tokenString string) (*LoginResponse, error) {
	claims, err := s.ValidateToken(tokenString)
	if err != nil {
		return nil, err
	}

	// 获取用户信息
	user, err := s.userService.userRepo.GetByID(ctx, claims.UserID)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	if user.Status != 1 {
		return nil, apperrors.NewWithHTTP(apperrors.CodeForbidden, 403, "user is disabled")
	}

	// 生成新的Token
	token, expiresAt, err := s.generateToken(user)
	if err != nil {
		s.logger.Error("failed to generate token", zap.Error(err))
		return nil, apperrors.ErrInternalError
	}

	return &LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User:      toUserResponse(user),
	}, nil
}

// GetUserFromToken 从Token获取用户信息
func (s *AuthService) GetUserFromToken(ctx context.Context, tokenString string) (*UserResponse, error) {
	claims, err := s.ValidateToken(tokenString)
	if err != nil {
		return nil, err
	}

	return s.userService.GetByID(ctx, claims.UserID)
}
