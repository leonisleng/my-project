package service

import (
	"context"
	"fmt"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"my-project/internal/cache"
	"my-project/internal/model"
	"my-project/internal/repository"
	apperrors "my-project/pkg/errors"
)

// UserService handles user business logic
type UserService struct {
	userRepo *repository.UserRepository
	cache    *cache.Cache
	logger   *zap.Logger
}

// NewUserService creates a new UserService
func NewUserService(userRepo *repository.UserRepository, cache *cache.Cache, logger *zap.Logger) *UserService {
	return &UserService{
		userRepo: userRepo,
		cache:    cache,
		logger:   logger,
	}
}

// CreateUserRequest represents the create user request
type CreateUserRequest struct {
	Username string `json:"username" binding:"required,min=3,max=50"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Nickname string `json:"nickname"`
}

// UpdateUserRequest represents the update user request
type UpdateUserRequest struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

// UserResponse represents the user response
type UserResponse struct {
	ID        uint   `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Nickname  string `json:"nickname"`
	Avatar    string `json:"avatar"`
	Status    int8   `json:"status"`
	CreatedAt string `json:"created_at"`
}

// toResponse converts a user model to response
func toResponse(user *model.User) *UserResponse {
	return &UserResponse{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		Nickname:  user.Nickname,
		Avatar:    user.Avatar,
		Status:    user.Status,
		CreatedAt: user.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

// Create creates a new user
func (s *UserService) Create(ctx context.Context, req *CreateUserRequest) (*UserResponse, error) {
	// Check if username exists
	exists, err := s.userRepo.ExistsByUsername(ctx, req.Username)
	if err != nil {
		s.logger.Error("failed to check username existence", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}
	if exists {
		return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "username already exists")
	}

	// Check if email exists
	exists, err = s.userRepo.ExistsByEmail(ctx, req.Email)
	if err != nil {
		s.logger.Error("failed to check email existence", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}
	if exists {
		return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "email already exists")
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("failed to hash password", zap.Error(err))
		return nil, apperrors.ErrInternalError
	}

	user := &model.User{
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashedPassword),
		Nickname: req.Nickname,
		Status:   1,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		s.logger.Error("failed to create user", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	s.logger.Info("user created", zap.Uint("user_id", user.ID))
	return toResponse(user), nil
}

// GetByID retrieves a user by ID
func (s *UserService) GetByID(ctx context.Context, id uint) (*UserResponse, error) {
	// Try to get from cache first
	cacheKey := fmt.Sprintf("user:%d", id)
	var user model.User
	if err := s.cache.Get(ctx, cacheKey, &user); err == nil {
		return toResponse(&user), nil
	}

	// Get from database
	userPtr, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	// Cache the result
	s.cache.Set(ctx, cacheKey, userPtr, 300) // 5 minutes

	return toResponse(userPtr), nil
}

// Update updates a user
func (s *UserService) Update(ctx context.Context, id uint, req *UpdateUserRequest) (*UserResponse, error) {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	if req.Nickname != "" {
		user.Nickname = req.Nickname
	}
	if req.Avatar != "" {
		user.Avatar = req.Avatar
	}

	if err := s.userRepo.Update(ctx, user); err != nil {
		s.logger.Error("failed to update user", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("user:%d", id)
	s.cache.Delete(ctx, cacheKey)

	s.logger.Info("user updated", zap.Uint("user_id", user.ID))
	return toResponse(user), nil
}

// Delete deletes a user
func (s *UserService) Delete(ctx context.Context, id uint) error {
	if err := s.userRepo.Delete(ctx, id); err != nil {
		s.logger.Error("failed to delete user", zap.Error(err))
		return apperrors.ErrDatabaseError
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("user:%d", id)
	s.cache.Delete(ctx, cacheKey)

	s.logger.Info("user deleted", zap.Uint("user_id", id))
	return nil
}

// List retrieves users with pagination
func (s *UserService) List(ctx context.Context, page, pageSize int) ([]*UserResponse, int64, error) {
	users, total, err := s.userRepo.List(ctx, page, pageSize)
	if err != nil {
		s.logger.Error("failed to list users", zap.Error(err))
		return nil, 0, apperrors.ErrDatabaseError
	}

	responses := make([]*UserResponse, len(users))
	for i, user := range users {
		responses[i] = toResponse(&user)
	}

	return responses, total, nil
}
