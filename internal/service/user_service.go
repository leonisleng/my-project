package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"my-project/internal/cache"
	"my-project/internal/model"
	"my-project/internal/repository"
	apperrors "my-project/pkg/errors"
)

// UserService handles user business logic
type UserService struct {
	userRepo   *repository.UserRepository
	smartCache *cache.SmartCache
	logger     *zap.Logger
}

// NewUserService creates a new UserService
func NewUserService(userRepo *repository.UserRepository, redisClient *redis.Client, logger *zap.Logger) *UserService {
	// Configure smart cache with protection features
	config := cache.DefaultSmartCacheConfig("user")
	config.DefaultTTL = 10 * time.Minute
	config.TTLJitter = 0.1 // 10% jitter to prevent avalanche
	config.EnableNull = true
	config.NullTTL = 1 * time.Minute

	return &UserService{
		userRepo:   userRepo,
		smartCache: cache.NewSmartCache(redisClient, config),
		logger:     logger,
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

// toUserResponse converts a user model to response
func toUserResponse(user *model.User) *UserResponse {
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

// toUserResponseList converts user models to response list
func toUserResponseList(users []model.User) []*UserResponse {
	result := make([]*UserResponse, len(users))
	for i := range users {
		result[i] = toUserResponse(&users[i])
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

	// Add to bloom filter (if enabled)
	_ = s.smartCache.AddToBloom(ctx, []string{fmt.Sprintf("id:%d", user.ID)})

	s.logger.Info("user created", zap.Uint("user_id", user.ID))
	return toUserResponse(user), nil
}

// GetByID retrieves a user by ID with SmartCache protection
// - SingleFlight: prevents cache breakdown
// - NullCache: prevents cache penetration
// - TTL jitter: prevents cache avalanche
func (s *UserService) GetByID(ctx context.Context, id uint) (*UserResponse, error) {
	cacheKey := fmt.Sprintf("id:%d", id)

	var user model.User
	err := s.smartCache.GetOrLoad(ctx, cacheKey, &user, func() (any, error) {
		// This loader is protected by SingleFlight
		userPtr, err := s.userRepo.GetByID(ctx, id)
		if err != nil {
			return nil, nil // Return nil to mark as non-existent
		}
		return userPtr, nil
	})

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, apperrors.ErrNotFound
		}
		s.logger.Error("failed to get user", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	if user.ID == 0 {
		return nil, apperrors.ErrNotFound
	}

	return toUserResponse(&user), nil
}

// GetByIDs retrieves multiple users by IDs with batch caching
func (s *UserService) GetByIDs(ctx context.Context, ids []uint) ([]*UserResponse, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	// Prepare cache keys
	keys := make([]string, len(ids))
	keyToID := make(map[string]uint)
	for i, id := range ids {
		key := fmt.Sprintf("id:%d", id)
		keys[i] = key
		keyToID[key] = id
	}

	// Try to get from cache
	cached := make(map[string]any)
	_ = s.smartCache.MGet(ctx, keys, cached)

	// Collect results and missing IDs
	resultMap := make(map[uint]*model.User)
	missingIDs := make([]uint, 0)

	for key, id := range keyToID {
		if val, ok := cached[key]; ok {
			if user, ok := val.(map[string]any); ok {
				// Reconstruct user from cached map
				u := &model.User{}
				if v, ok := user["id"].(float64); ok {
					u.ID = uint(v)
				}
				if v, ok := user["username"].(string); ok {
					u.Username = v
				}
				if v, ok := user["email"].(string); ok {
					u.Email = v
				}
				if v, ok := user["nickname"].(string); ok {
					u.Nickname = v
				}
				if v, ok := user["avatar"].(string); ok {
					u.Avatar = v
				}
				if v, ok := user["status"].(float64); ok {
					u.Status = int8(v)
				}
				resultMap[id] = u
				continue
			}
		}
		missingIDs = append(missingIDs, id)
	}

	// Load missing from database
	if len(missingIDs) > 0 {
		users, err := s.userRepo.GetAll(ctx, repository.WhereIn("id", missingIDs))
		if err != nil {
			s.logger.Error("failed to get users by ids", zap.Error(err))
			return nil, apperrors.ErrDatabaseError
		}

		// Cache the loaded users
		toCache := make(map[string]any)
		for i := range users {
			key := fmt.Sprintf("id:%d", users[i].ID)
			toCache[key] = &users[i]
			resultMap[users[i].ID] = &users[i]
		}

		if len(toCache) > 0 {
			_ = s.smartCache.MSet(ctx, toCache)
		}
	}

	// Build result in original order
	results := make([]*UserResponse, 0, len(ids))
	for _, id := range ids {
		if user, ok := resultMap[id]; ok {
			results = append(results, toUserResponse(user))
		}
	}

	return results, nil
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
	cacheKey := fmt.Sprintf("id:%d", id)
	_ = s.smartCache.Invalidate(ctx, cacheKey)

	s.logger.Info("user updated", zap.Uint("user_id", user.ID))
	return toUserResponse(user), nil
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
	cacheKey := fmt.Sprintf("id:%d", id)
	_ = s.smartCache.Invalidate(ctx, cacheKey)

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
		List:     toUserResponseList(result.List),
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

	return toUserResponseList(users), nil
}

// ===== 条件查询请求 =====

// SearchUserRequest 用户条件查询请求
type SearchUserRequest struct {
	Username  string `form:"username" json:"username"`     // 精确匹配用户名
	Email     string `form:"email" json:"email"`           // 精确匹配邮箱
	Nickname  string `form:"nickname" json:"nickname"`     // 模糊匹配昵称
	Status    *int8  `form:"status" json:"status"`         // 状态筛选
	StartTime string `form:"start_time" json:"start_time"` // 创建时间起始 (格式: 2006-01-02)
	EndTime   string `form:"end_time" json:"end_time"`     // 创建时间截止 (格式: 2006-01-02)
}

// Search 按条件查询所有用户（不分页）
func (s *UserService) Search(ctx context.Context, req *SearchUserRequest) ([]*UserResponse, error) {
	var opts []repository.QueryOption

	// 精确匹配用户名
	if req.Username != "" {
		opts = append(opts, repository.WhereEqual("username", req.Username))
	}

	// 精确匹配邮箱
	if req.Email != "" {
		opts = append(opts, repository.WhereEqual("email", req.Email))
	}

	// 模糊匹配昵称
	if req.Nickname != "" {
		opts = append(opts, repository.WhereLike("nickname", req.Nickname))
	}

	// 状态筛选
	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	// 时间范围筛选
	if req.StartTime != "" {
		opts = append(opts, repository.Where("created_at >= ?", req.StartTime+" 00:00:00"))
	}
	if req.EndTime != "" {
		opts = append(opts, repository.Where("created_at <= ?", req.EndTime+" 23:59:59"))
	}

	opts = append(opts, repository.OrderBy("created_at", true))

	users, err := s.userRepo.GetAll(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to search users", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toUserResponseList(users), nil
}

// ===== 用户认证相关 =====

// RegisterRequest 用户注册请求
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=50"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Nickname string `json:"nickname"`
}

// LoginRequest 用户登录请求
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse 登录响应
type LoginResponse struct {
	Token     string        `json:"token"`
	ExpiresAt int64         `json:"expires_at"`
	User      *UserResponse `json:"user"`
}

// Register 用户注册
func (s *UserService) Register(ctx context.Context, req *RegisterRequest) (*UserResponse, error) {
	// 检查用户名是否存在
	exists, err := s.userRepo.ExistsByUsername(ctx, req.Username)
	if err != nil {
		s.logger.Error("failed to check username existence", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}
	if exists {
		return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "username already exists")
	}

	// 检查邮箱是否存在
	exists, err = s.userRepo.ExistsByEmail(ctx, req.Email)
	if err != nil {
		s.logger.Error("failed to check email existence", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}
	if exists {
		return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "email already exists")
	}

	// 密码加密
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

	// 添加到布隆过滤器
	_ = s.smartCache.AddToBloom(ctx, []string{fmt.Sprintf("id:%d", user.ID)})

	s.logger.Info("user registered", zap.Uint("user_id", user.ID), zap.String("username", user.Username))
	return toUserResponse(user), nil
}

// ValidatePassword 验证用户密码
func (s *UserService) ValidatePassword(ctx context.Context, username, password string) (*model.User, error) {
	user, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return nil, apperrors.NewWithHTTP(apperrors.CodeUnauthorized, 401, "invalid username or password")
	}

	if user.Status != 1 {
		return nil, apperrors.NewWithHTTP(apperrors.CodeForbidden, 403, "user is disabled")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, apperrors.NewWithHTTP(apperrors.CodeUnauthorized, 401, "invalid username or password")
	}

	return user, nil
}

// GetByUsername 根据用户名获取用户
func (s *UserService) GetByUsername(ctx context.Context, username string) (*UserResponse, error) {
	user, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	return toUserResponse(user), nil
}
