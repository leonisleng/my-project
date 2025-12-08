package service

import (
	"context"
	"fmt"
	"time"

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

// ListUserRequest represents the list user request with filters
type ListUserRequest struct {
	Page     int    `form:"page" json:"page"`
	PageSize int    `form:"page_size" json:"page_size"`
	Keyword  string `form:"keyword" json:"keyword"`   // search by username or email
	Status   *int8  `form:"status" json:"status"`     // filter by status
	OrderBy  string `form:"order_by" json:"order_by"` // order field
	Desc     bool   `form:"desc" json:"desc"`         // order direction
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

// toResponseList converts user models to response list
func toResponseList(users []model.User) []*UserResponse {
	result := make([]*UserResponse, len(users))
	for i := range users {
		result[i] = toResponse(&users[i])
	}
	return result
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
	s.cache.Set(ctx, cacheKey, userPtr, 5*time.Minute)

	return toResponse(userPtr), nil
}

// Update updates a user
func (s *UserService) Update(ctx context.Context, id uint, req *UpdateUserRequest) (*UserResponse, error) {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	// Update fields
	updates := make(map[string]any)
	if req.Nickname != "" {
		updates["nickname"] = req.Nickname
		user.Nickname = req.Nickname
	}
	if req.Avatar != "" {
		updates["avatar"] = req.Avatar
		user.Avatar = req.Avatar
	}

	if len(updates) > 0 {
		if err := s.userRepo.UpdateFields(ctx, id, updates); err != nil {
			s.logger.Error("failed to update user", zap.Error(err))
			return nil, apperrors.ErrDatabaseError
		}
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("user:%d", id)
	s.cache.Delete(ctx, cacheKey)

	s.logger.Info("user updated", zap.Uint("user_id", user.ID))
	return toResponse(user), nil
}

// Delete deletes a user
func (s *UserService) Delete(ctx context.Context, id uint) error {
	// Check if user exists
	exists, err := s.userRepo.Exists(ctx, repository.WhereEqual("id", id))
	if err != nil {
		s.logger.Error("failed to check user existence", zap.Error(err))
		return apperrors.ErrDatabaseError
	}
	if !exists {
		return apperrors.ErrNotFound
	}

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

// List retrieves users with filters and pagination
func (s *UserService) List(ctx context.Context, req *ListUserRequest) (*repository.PageResult[*UserResponse], error) {
	// Build query options
	var opts []repository.QueryOption

	// Filter by keyword
	if req.Keyword != "" {
		opts = append(opts, repository.Where(
			"username LIKE ? OR email LIKE ? OR nickname LIKE ?",
			"%"+req.Keyword+"%", "%"+req.Keyword+"%", "%"+req.Keyword+"%",
		))
	}

	// Filter by status
	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	// Order by
	orderField := "created_at"
	if req.OrderBy != "" {
		// Whitelist allowed order fields
		allowedFields := map[string]bool{
			"id": true, "username": true, "email": true,
			"created_at": true, "updated_at": true,
		}
		if allowedFields[req.OrderBy] {
			orderField = req.OrderBy
		}
	}
	opts = append(opts, repository.OrderBy(orderField, req.Desc))

	// Get page
	result, err := s.userRepo.GetPage(ctx, req.Page, req.PageSize, opts...)
	if err != nil {
		s.logger.Error("failed to list users", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return &repository.PageResult[*UserResponse]{
		List:     toResponseList(result.List),
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// GetAll retrieves all users matching conditions (no pagination)
func (s *UserService) GetAll(ctx context.Context, status *int8) ([]*UserResponse, error) {
	var opts []repository.QueryOption

	if status != nil {
		opts = append(opts, repository.WhereEqual("status", *status))
	}
	opts = append(opts, repository.OrderBy("created_at", true))

	users, err := s.userRepo.GetAll(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to get all users", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toResponseList(users), nil
}
