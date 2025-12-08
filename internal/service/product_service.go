package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"my-project/internal/cache"
	"my-project/internal/idempotent"
	"my-project/internal/lock"
	"my-project/internal/model"
	"my-project/internal/repository"
	apperrors "my-project/pkg/errors"
)

// ProductService handles product business logic with concurrency control
type ProductService struct {
	db         *gorm.DB
	repo       *repository.BaseRepository[model.Product]
	smartCache *cache.SmartCache
	locker     *lock.Locker
	idempotent *idempotent.Handler
	logger     *zap.Logger
}

// NewProductService creates a new ProductService
func NewProductService(
	db *gorm.DB,
	redisClient *redis.Client,
	locker *lock.Locker,
	idempotent *idempotent.Handler,
	logger *zap.Logger,
) *ProductService {
	// Configure smart cache
	config := cache.DefaultSmartCacheConfig("product")
	config.DefaultTTL = 10 * time.Minute
	config.TTLJitter = 0.1
	config.EnableNull = true
	config.NullTTL = 1 * time.Minute

	return &ProductService{
		db:         db,
		repo:       repository.NewBaseRepository[model.Product](db),
		smartCache: cache.NewSmartCache(redisClient, config),
		locker:     locker,
		idempotent: idempotent,
		logger:     logger,
	}
}

// ===== Request/Response DTOs =====

// CreateProductRequest represents the create product request
type CreateProductRequest struct {
	Name        string  `json:"name" binding:"required,min=1,max=100"`
	Description string  `json:"description" binding:"max=500"`
	Price       float64 `json:"price" binding:"required,gt=0"`
	Stock       int     `json:"stock" binding:"gte=0"`
}

// UpdateProductRequest represents the update product request
type UpdateProductRequest struct {
	Name        *string  `json:"name" binding:"omitempty,min=1,max=100"`
	Description *string  `json:"description" binding:"omitempty,max=500"`
	Price       *float64 `json:"price" binding:"omitempty,gt=0"`
	Stock       *int     `json:"stock" binding:"omitempty,gte=0"`
	Status      *int8    `json:"status" binding:"omitempty,oneof=0 1"`
}

// ListProductRequest represents the list product request
type ListProductRequest struct {
	Page     int      `form:"page" json:"page"`
	PageSize int      `form:"page_size" json:"page_size"`
	Keyword  string   `form:"keyword" json:"keyword"`
	Status   *int8    `form:"status" json:"status"`
	MinPrice *float64 `form:"min_price" json:"min_price"`
	MaxPrice *float64 `form:"max_price" json:"max_price"`
	OrderBy  string   `form:"order_by" json:"order_by"`
	Desc     bool     `form:"desc" json:"desc"`
}

// DeductStockRequest represents the stock deduction request
type DeductStockRequest struct {
	ProductID uint `json:"product_id" binding:"required"`
	Quantity  int  `json:"quantity" binding:"required,gt=0"`
}

// ProductResponse represents the product response
type ProductResponse struct {
	ID          uint    `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
	Status      int8    `json:"status"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// toProductResponse converts a product model to response
func toProductResponse(p *model.Product) *ProductResponse {
	return &ProductResponse{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Price:       p.Price,
		Stock:       p.Stock,
		Status:      p.Status,
		CreatedAt:   p.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:   p.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func toProductResponseList(products []model.Product) []*ProductResponse {
	result := make([]*ProductResponse, len(products))
	for i := range products {
		result[i] = toProductResponse(&products[i])
	}
	return result
}

// ===== CRUD Operations with Caching =====

// Create creates a new product
func (s *ProductService) Create(ctx context.Context, req *CreateProductRequest) (*ProductResponse, error) {
	product := &model.Product{
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Stock:       req.Stock,
		Status:      1,
	}

	if err := s.repo.Create(ctx, product); err != nil {
		s.logger.Error("failed to create product", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	// Add to bloom filter
	_ = s.smartCache.AddToBloom(ctx, []string{fmt.Sprintf("id:%d", product.ID)})

	s.logger.Info("product created", zap.Uint("product_id", product.ID))
	return toProductResponse(product), nil
}

// GetByID retrieves a product by ID with SmartCache protection
func (s *ProductService) GetByID(ctx context.Context, id uint) (*ProductResponse, error) {
	cacheKey := fmt.Sprintf("id:%d", id)

	var product model.Product
	err := s.smartCache.GetOrLoad(ctx, cacheKey, &product, func() (any, error) {
		p, err := s.repo.GetByID(ctx, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return p, nil
	})

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, apperrors.ErrNotFound
		}
		s.logger.Error("failed to get product", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	if product.ID == 0 {
		return nil, apperrors.ErrNotFound
	}

	return toProductResponse(&product), nil
}

// GetByIDs retrieves multiple products by IDs with batch caching
func (s *ProductService) GetByIDs(ctx context.Context, ids []uint) ([]*ProductResponse, error) {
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
	resultMap := make(map[uint]*model.Product)
	missingIDs := make([]uint, 0)

	for key, id := range keyToID {
		if _, ok := cached[key]; ok {
			// Cache hit - skip for now, need proper deserialization
			continue
		}
		missingIDs = append(missingIDs, id)
	}

	// Load missing from database
	if len(missingIDs) > 0 {
		products, err := s.repo.GetAll(ctx, repository.WhereIn("id", missingIDs))
		if err != nil {
			return nil, apperrors.ErrDatabaseError
		}

		// Cache the loaded products
		toCache := make(map[string]any)
		for i := range products {
			key := fmt.Sprintf("id:%d", products[i].ID)
			toCache[key] = &products[i]
			resultMap[products[i].ID] = &products[i]
		}

		if len(toCache) > 0 {
			_ = s.smartCache.MSet(ctx, toCache)
		}
	}

	// Build result
	results := make([]*ProductResponse, 0, len(resultMap))
	for _, p := range resultMap {
		results = append(results, toProductResponse(p))
	}

	return results, nil
}

// Update updates a product
func (s *ProductService) Update(ctx context.Context, id uint, req *UpdateProductRequest) (*ProductResponse, error) {
	product, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.ErrDatabaseError
	}

	// Build updates map
	updates := make(map[string]any)
	if req.Name != nil {
		updates["name"] = *req.Name
		product.Name = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
		product.Description = *req.Description
	}
	if req.Price != nil {
		updates["price"] = *req.Price
		product.Price = *req.Price
	}
	if req.Stock != nil {
		updates["stock"] = *req.Stock
		product.Stock = *req.Stock
	}
	if req.Status != nil {
		updates["status"] = *req.Status
		product.Status = *req.Status
	}

	if len(updates) > 0 {
		if err := s.repo.UpdateFields(ctx, id, updates); err != nil {
			s.logger.Error("failed to update product", zap.Error(err))
			return nil, apperrors.ErrDatabaseError
		}
	}

	// Invalidate cache
	_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("id:%d", id))

	s.logger.Info("product updated", zap.Uint("product_id", id))
	return toProductResponse(product), nil
}

// Delete deletes a product
func (s *ProductService) Delete(ctx context.Context, id uint) error {
	exists, err := s.repo.Exists(ctx, repository.WhereEqual("id", id))
	if err != nil {
		return apperrors.ErrDatabaseError
	}
	if !exists {
		return apperrors.ErrNotFound
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		s.logger.Error("failed to delete product", zap.Error(err))
		return apperrors.ErrDatabaseError
	}

	// Invalidate cache
	_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("id:%d", id))

	s.logger.Info("product deleted", zap.Uint("product_id", id))
	return nil
}

// List retrieves products with filters and pagination
func (s *ProductService) List(ctx context.Context, req *ListProductRequest) (*repository.PageResult[*ProductResponse], error) {
	var opts []repository.QueryOption

	// Filter by keyword
	if req.Keyword != "" {
		opts = append(opts, repository.Where(
			"name LIKE ? OR description LIKE ?",
			"%"+req.Keyword+"%", "%"+req.Keyword+"%",
		))
	}

	// Filter by status
	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	// Filter by price range
	if req.MinPrice != nil {
		opts = append(opts, repository.Where("price >= ?", *req.MinPrice))
	}
	if req.MaxPrice != nil {
		opts = append(opts, repository.Where("price <= ?", *req.MaxPrice))
	}

	// Order by
	orderField := "created_at"
	if req.OrderBy != "" {
		allowedFields := map[string]bool{
			"id": true, "name": true, "price": true, "stock": true,
			"created_at": true, "updated_at": true,
		}
		if allowedFields[req.OrderBy] {
			orderField = req.OrderBy
		}
	}
	opts = append(opts, repository.OrderBy(orderField, req.Desc))

	result, err := s.repo.GetPage(ctx, req.Page, req.PageSize, opts...)
	if err != nil {
		s.logger.Error("failed to list products", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return &repository.PageResult[*ProductResponse]{
		List:     toProductResponseList(result.List),
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// ===== Concurrency Control Operations =====

// DeductStock deducts stock with distributed lock to prevent overselling
// Uses distributed lock for critical section protection
func (s *ProductService) DeductStock(ctx context.Context, productID uint, quantity int) error {
	lockKey := fmt.Sprintf("product:stock:%d", productID)

	return s.locker.WithLockRetry(ctx, lockKey, 10*time.Second, 100*time.Millisecond, 5, func() error {
		// Get current product
		product, err := s.repo.GetByID(ctx, productID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.ErrNotFound
			}
			return apperrors.ErrDatabaseError
		}

		// Check stock
		if product.Stock < quantity {
			return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "insufficient stock")
		}

		// Deduct stock
		if err := s.repo.UpdateFields(ctx, productID, map[string]any{
			"stock": gorm.Expr("stock - ?", quantity),
		}); err != nil {
			return apperrors.ErrDatabaseError
		}

		// Invalidate cache
		_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("id:%d", productID))

		return nil
	})
}

// DeductStockIdempotent deducts stock with idempotency protection
// Uses idempotency key to prevent duplicate deductions
func (s *ProductService) DeductStockIdempotent(ctx context.Context, idempotencyKey string, productID uint, quantity int) error {
	_, err := s.idempotent.Execute(ctx, idempotencyKey, func() (any, error) {
		if err := s.DeductStock(ctx, productID, quantity); err != nil {
			return nil, err
		}
		return map[string]any{
			"product_id": productID,
			"quantity":   quantity,
			"success":    true,
		}, nil
	})

	if err != nil {
		if errors.Is(err, idempotent.ErrDuplicateRequest) {
			// Already processed, return success
			return nil
		}
		if errors.Is(err, idempotent.ErrRequestInProgress) {
			return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 409, "request is being processed")
		}
		return err
	}

	return nil
}

// RestoreStock restores stock (for order cancellation)
func (s *ProductService) RestoreStock(ctx context.Context, productID uint, quantity int) error {
	lockKey := fmt.Sprintf("product:stock:%d", productID)

	return s.locker.WithLock(ctx, lockKey, 10*time.Second, func() error {
		if err := s.repo.UpdateFields(ctx, productID, map[string]any{
			"stock": gorm.Expr("stock + ?", quantity),
		}); err != nil {
			return apperrors.ErrDatabaseError
		}

		// Invalidate cache
		_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("id:%d", productID))

		return nil
	})
}

// WarmUpHotProducts pre-loads hot products into cache
func (s *ProductService) WarmUpHotProducts(ctx context.Context) error {
	return s.smartCache.WarmUp(ctx, func() (map[string]any, error) {
		products, err := s.repo.GetAll(ctx,
			repository.WhereEqual("status", 1),
			repository.OrderBy("id", true),
		)
		if err != nil {
			return nil, err
		}

		result := make(map[string]any, len(products))
		for i := range products {
			key := fmt.Sprintf("id:%d", products[i].ID)
			result[key] = &products[i]
		}
		return result, nil
	}, 30*time.Minute)
}

// ===== 条件查询 =====

// SearchProductRequest 产品条件查询请求
type SearchProductRequest struct {
	Name      string   `form:"name" json:"name"`             // 模糊匹配名称
	Status    *int8    `form:"status" json:"status"`         // 状态筛选
	MinPrice  *float64 `form:"min_price" json:"min_price"`   // 最低价格
	MaxPrice  *float64 `form:"max_price" json:"max_price"`   // 最高价格
	MinStock  *int     `form:"min_stock" json:"min_stock"`   // 最低库存
	MaxStock  *int     `form:"max_stock" json:"max_stock"`   // 最高库存
	HasStock  *bool    `form:"has_stock" json:"has_stock"`   // 是否有库存
	StartTime string   `form:"start_time" json:"start_time"` // 创建时间起始
	EndTime   string   `form:"end_time" json:"end_time"`     // 创建时间截止
}

// Search 按条件查询所有产品（不分页）
func (s *ProductService) Search(ctx context.Context, req *SearchProductRequest) ([]*ProductResponse, error) {
	var opts []repository.QueryOption

	// 模糊匹配名称
	if req.Name != "" {
		opts = append(opts, repository.WhereLike("name", req.Name))
	}

	// 状态筛选
	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	// 价格范围
	if req.MinPrice != nil {
		opts = append(opts, repository.Where("price >= ?", *req.MinPrice))
	}
	if req.MaxPrice != nil {
		opts = append(opts, repository.Where("price <= ?", *req.MaxPrice))
	}

	// 库存范围
	if req.MinStock != nil {
		opts = append(opts, repository.Where("stock >= ?", *req.MinStock))
	}
	if req.MaxStock != nil {
		opts = append(opts, repository.Where("stock <= ?", *req.MaxStock))
	}

	// 是否有库存
	if req.HasStock != nil {
		if *req.HasStock {
			opts = append(opts, repository.Where("stock > 0"))
		} else {
			opts = append(opts, repository.Where("stock = 0"))
		}
	}

	// 时间范围
	if req.StartTime != "" {
		opts = append(opts, repository.Where("created_at >= ?", req.StartTime+" 00:00:00"))
	}
	if req.EndTime != "" {
		opts = append(opts, repository.Where("created_at <= ?", req.EndTime+" 23:59:59"))
	}

	opts = append(opts, repository.OrderBy("created_at", true))

	products, err := s.repo.GetAll(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to search products", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toProductResponseList(products), nil
}

// GetAllActive 获取所有上架产品
func (s *ProductService) GetAllActive(ctx context.Context) ([]*ProductResponse, error) {
	products, err := s.repo.GetAll(ctx,
		repository.WhereEqual("status", 1),
		repository.OrderBy("created_at", true),
	)
	if err != nil {
		s.logger.Error("failed to get active products", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toProductResponseList(products), nil
}
