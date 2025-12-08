package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"my-project/internal/cache"
	"my-project/internal/idempotent"
	"my-project/internal/lock"
	"my-project/internal/model"
	"my-project/internal/repository"
	apperrors "my-project/pkg/errors"
)

// OrderService handles order business logic with full concurrency control
type OrderService struct {
	db            *gorm.DB
	orderRepo     *repository.BaseRepository[model.Order]
	orderItemRepo *repository.BaseRepository[model.OrderItem]
	productRepo   *repository.BaseRepository[model.Product]
	smartCache    *cache.SmartCache
	locker        *lock.Locker
	idempotent    *idempotent.Handler
	logger        *zap.Logger
}

// NewOrderService creates a new OrderService
func NewOrderService(
	db *gorm.DB,
	redisClient *redis.Client,
	locker *lock.Locker,
	idempotent *idempotent.Handler,
	logger *zap.Logger,
) *OrderService {
	config := cache.DefaultSmartCacheConfig("order")
	config.DefaultTTL = 5 * time.Minute
	config.TTLJitter = 0.1
	config.EnableNull = true
	config.NullTTL = 30 * time.Second

	return &OrderService{
		db:            db,
		orderRepo:     repository.NewBaseRepository[model.Order](db),
		orderItemRepo: repository.NewBaseRepository[model.OrderItem](db),
		productRepo:   repository.NewBaseRepository[model.Product](db),
		smartCache:    cache.NewSmartCache(redisClient, config),
		locker:        locker,
		idempotent:    idempotent,
		logger:        logger,
	}
}

// ===== Request/Response DTOs =====

// CreateOrderRequest represents the create order request
type CreateOrderRequest struct {
	UserID uint             `json:"user_id" binding:"required"`
	Items  []OrderItemInput `json:"items" binding:"required,min=1,dive"`
	Remark string           `json:"remark" binding:"max=500"`
}

// OrderItemInput represents an order item in the request
type OrderItemInput struct {
	ProductID uint `json:"product_id" binding:"required"`
	Quantity  int  `json:"quantity" binding:"required,gt=0"`
}

// PayOrderRequest represents the pay order request
type PayOrderRequest struct {
	PaymentMethod string `json:"payment_method" binding:"required,oneof=alipay wechat credit_card"`
}

// ListOrderRequest represents the list order request
type ListOrderRequest struct {
	Page     int    `form:"page" json:"page"`
	PageSize int    `form:"page_size" json:"page_size"`
	UserID   *uint  `form:"user_id" json:"user_id"`
	Status   *int8  `form:"status" json:"status"`
	OrderBy  string `form:"order_by" json:"order_by"`
	Desc     bool   `form:"desc" json:"desc"`
}

// OrderResponse represents the order response
type OrderResponse struct {
	ID        uint                 `json:"id"`
	OrderNo   string               `json:"order_no"`
	UserID    uint                 `json:"user_id"`
	Status    int8                 `json:"status"`
	StatusStr string               `json:"status_str"`
	Total     float64              `json:"total"`
	Remark    string               `json:"remark"`
	PayTime   *string              `json:"pay_time,omitempty"`
	Items     []*OrderItemResponse `json:"items,omitempty"`
	CreatedAt string               `json:"created_at"`
	UpdatedAt string               `json:"updated_at"`
}

// OrderItemResponse represents an order item in the response
type OrderItemResponse struct {
	ID          uint    `json:"id"`
	ProductID   uint    `json:"product_id"`
	ProductName string  `json:"product_name,omitempty"`
	Quantity    int     `json:"quantity"`
	Price       float64 `json:"price"`
	Subtotal    float64 `json:"subtotal"`
}

// getStatusStr returns the string representation of order status
func getStatusStr(status int8) string {
	switch status {
	case 0:
		return "pending"
	case 1:
		return "paid"
	case 2:
		return "shipped"
	case 3:
		return "completed"
	case -1:
		return "cancelled"
	default:
		return "unknown"
	}
}

// toOrderResponse converts an order model to response
func toOrderResponse(order *model.Order, items []model.OrderItem) *OrderResponse {
	resp := &OrderResponse{
		ID:        order.ID,
		OrderNo:   order.OrderNo,
		UserID:    order.UserID,
		Status:    order.Status,
		StatusStr: getStatusStr(order.Status),
		Total:     order.Total,
		Remark:    order.Remark,
		CreatedAt: order.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt: order.UpdatedAt.Format("2006-01-02 15:04:05"),
	}

	if order.PayTime != nil {
		payTimeStr := order.PayTime.Format("2006-01-02 15:04:05")
		resp.PayTime = &payTimeStr
	}

	if len(items) > 0 {
		resp.Items = make([]*OrderItemResponse, len(items))
		for i, item := range items {
			resp.Items[i] = &OrderItemResponse{
				ID:        item.ID,
				ProductID: item.ProductID,
				Quantity:  item.Quantity,
				Price:     item.Price,
				Subtotal:  item.Price * float64(item.Quantity),
			}
		}
	}

	return resp
}

// toOrderResponseList converts order models to response list
func toOrderResponseList(orders []model.Order) []*OrderResponse {
	result := make([]*OrderResponse, len(orders))
	for i := range orders {
		result[i] = toOrderResponse(&orders[i], nil)
	}
	return result
}

// ===== Order Operations with Concurrency Control =====

// Create creates a new order with full protection:
// - Idempotency: prevents duplicate order creation
// - Distributed lock: prevents race conditions per user
// - Transaction: ensures atomicity
func (s *OrderService) Create(ctx context.Context, idempotencyKey string, req *CreateOrderRequest) (*OrderResponse, error) {
	// Use idempotency to prevent duplicate orders
	result, err := s.idempotent.Execute(ctx, "order:create:"+idempotencyKey, func() (any, error) {
		return s.createOrderInternal(ctx, req)
	})

	if err != nil {
		if errors.Is(err, idempotent.ErrDuplicateRequest) {
			// Return the previous result
			var prevOrder OrderResponse
			if getErr := s.idempotent.GetResult(ctx, "order:create:"+idempotencyKey, &prevOrder); getErr == nil {
				return &prevOrder, nil
			}
			return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 409, "order already created")
		}
		if errors.Is(err, idempotent.ErrRequestInProgress) {
			return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 409, "order creation in progress")
		}
		return nil, err
	}

	if order, ok := result.(*OrderResponse); ok {
		return order, nil
	}

	return nil, apperrors.ErrInternalError
}

// createOrderInternal handles the actual order creation logic
func (s *OrderService) createOrderInternal(ctx context.Context, req *CreateOrderRequest) (*OrderResponse, error) {
	// Use distributed lock to prevent race conditions for the same user
	lockKey := fmt.Sprintf("user:order:%d", req.UserID)

	var orderResp *OrderResponse

	err := s.locker.WithLockRetry(ctx, lockKey, 30*time.Second, 100*time.Millisecond, 5, func() error {
		// Use transaction for atomicity
		return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			productRepo := repository.NewBaseRepository[model.Product](tx)
			orderRepo := repository.NewBaseRepository[model.Order](tx)
			orderItemRepo := repository.NewBaseRepository[model.OrderItem](tx)

			// Calculate total and validate products
			var total float64
			productPrices := make(map[uint]float64)

			for _, item := range req.Items {
				product, err := productRepo.GetByID(ctx, item.ProductID)
				if err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400,
							fmt.Sprintf("product %d not found", item.ProductID))
					}
					return apperrors.ErrDatabaseError
				}

				if product.Status != 1 {
					return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400,
						fmt.Sprintf("product %d is not available", item.ProductID))
				}

				if product.Stock < item.Quantity {
					return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400,
						fmt.Sprintf("insufficient stock for product %d", item.ProductID))
				}

				productPrices[item.ProductID] = product.Price
				total += product.Price * float64(item.Quantity)

				// Deduct stock
				if err := productRepo.UpdateFields(ctx, item.ProductID, map[string]any{
					"stock": gorm.Expr("stock - ?", item.Quantity),
				}); err != nil {
					return apperrors.ErrDatabaseError
				}
			}

			// Create order
			order := &model.Order{
				OrderNo: generateOrderNo(),
				UserID:  req.UserID,
				Status:  0, // pending
				Total:   total,
				Remark:  req.Remark,
			}

			if err := orderRepo.Create(ctx, order); err != nil {
				return apperrors.ErrDatabaseError
			}

			// Create order items
			orderItems := make([]model.OrderItem, len(req.Items))
			for i, item := range req.Items {
				orderItems[i] = model.OrderItem{
					OrderID:   order.ID,
					ProductID: item.ProductID,
					Quantity:  item.Quantity,
					Price:     productPrices[item.ProductID],
				}
			}

			if err := orderItemRepo.CreateBatch(ctx, orderItems); err != nil {
				return apperrors.ErrDatabaseError
			}

			orderResp = toOrderResponse(order, orderItems)
			return nil
		})
	})

	if err != nil {
		if errors.Is(err, lock.ErrLockNotAcquired) {
			return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 409, "please wait, another order is being processed")
		}
		return nil, err
	}

	s.logger.Info("order created", zap.String("order_no", orderResp.OrderNo), zap.Uint("user_id", req.UserID))
	return orderResp, nil
}

// GetByID retrieves an order by ID with caching
func (s *OrderService) GetByID(ctx context.Context, id uint) (*OrderResponse, error) {
	cacheKey := fmt.Sprintf("id:%d", id)

	var order model.Order
	err := s.smartCache.GetOrLoad(ctx, cacheKey, &order, func() (any, error) {
		o, err := s.orderRepo.GetByID(ctx, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return o, nil
	})

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.ErrDatabaseError
	}

	if order.ID == 0 {
		return nil, apperrors.ErrNotFound
	}

	// Get order items
	items, err := s.orderItemRepo.GetAll(ctx, repository.WhereEqual("order_id", id))
	if err != nil {
		return nil, apperrors.ErrDatabaseError
	}

	return toOrderResponse(&order, items), nil
}

// GetByOrderNo retrieves an order by order number
func (s *OrderService) GetByOrderNo(ctx context.Context, orderNo string) (*OrderResponse, error) {
	cacheKey := fmt.Sprintf("no:%s", orderNo)

	var order model.Order
	err := s.smartCache.GetOrLoad(ctx, cacheKey, &order, func() (any, error) {
		o, err := s.orderRepo.GetOne(ctx, repository.WhereEqual("order_no", orderNo))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return o, nil
	})

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.ErrDatabaseError
	}

	if order.ID == 0 {
		return nil, apperrors.ErrNotFound
	}

	// Get order items
	items, err := s.orderItemRepo.GetAll(ctx, repository.WhereEqual("order_id", order.ID))
	if err != nil {
		return nil, apperrors.ErrDatabaseError
	}

	return toOrderResponse(&order, items), nil
}

// Pay processes payment for an order with idempotency protection
func (s *OrderService) Pay(ctx context.Context, orderID uint, idempotencyKey string, req *PayOrderRequest) (*OrderResponse, error) {
	result, err := s.idempotent.Execute(ctx, "order:pay:"+idempotencyKey, func() (any, error) {
		return s.payOrderInternal(ctx, orderID, req)
	})

	if err != nil {
		if errors.Is(err, idempotent.ErrDuplicateRequest) {
			// Payment already processed, get the order
			return s.GetByID(ctx, orderID)
		}
		if errors.Is(err, idempotent.ErrRequestInProgress) {
			return nil, apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 409, "payment in progress")
		}
		return nil, err
	}

	if order, ok := result.(*OrderResponse); ok {
		return order, nil
	}

	return nil, apperrors.ErrInternalError
}

// payOrderInternal handles the actual payment logic
func (s *OrderService) payOrderInternal(ctx context.Context, orderID uint, req *PayOrderRequest) (*OrderResponse, error) {
	lockKey := fmt.Sprintf("order:pay:%d", orderID)

	var orderResp *OrderResponse

	err := s.locker.WithLock(ctx, lockKey, 30*time.Second, func() error {
		order, err := s.orderRepo.GetByID(ctx, orderID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.ErrNotFound
			}
			return apperrors.ErrDatabaseError
		}

		if order.Status != 0 {
			return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "order cannot be paid")
		}

		// Process payment (mock)
		now := time.Now()
		if err := s.orderRepo.UpdateFields(ctx, orderID, map[string]any{
			"status":   1, // paid
			"pay_time": now,
		}); err != nil {
			return apperrors.ErrDatabaseError
		}

		order.Status = 1
		order.PayTime = &now

		// Invalidate cache
		_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("id:%d", orderID))
		_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("no:%s", order.OrderNo))

		items, _ := s.orderItemRepo.GetAll(ctx, repository.WhereEqual("order_id", orderID))
		orderResp = toOrderResponse(order, items)

		return nil
	})

	if err != nil {
		return nil, err
	}

	s.logger.Info("order paid", zap.Uint("order_id", orderID))
	return orderResp, nil
}

// Cancel cancels an order and restores stock
func (s *OrderService) Cancel(ctx context.Context, orderID uint) (*OrderResponse, error) {
	lockKey := fmt.Sprintf("order:cancel:%d", orderID)

	var orderResp *OrderResponse

	err := s.locker.WithLock(ctx, lockKey, 30*time.Second, func() error {
		return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			orderRepo := repository.NewBaseRepository[model.Order](tx)
			orderItemRepo := repository.NewBaseRepository[model.OrderItem](tx)
			productRepo := repository.NewBaseRepository[model.Product](tx)

			order, err := orderRepo.GetByID(ctx, orderID)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return apperrors.ErrNotFound
				}
				return apperrors.ErrDatabaseError
			}

			if order.Status != 0 {
				return apperrors.NewWithHTTP(apperrors.CodeInvalidParam, 400, "only pending orders can be cancelled")
			}

			// Get order items
			items, err := orderItemRepo.GetAll(ctx, repository.WhereEqual("order_id", orderID))
			if err != nil {
				return apperrors.ErrDatabaseError
			}

			// Restore stock for each item
			for _, item := range items {
				if err := productRepo.UpdateFields(ctx, item.ProductID, map[string]any{
					"stock": gorm.Expr("stock + ?", item.Quantity),
				}); err != nil {
					return apperrors.ErrDatabaseError
				}
			}

			// Update order status
			if err := orderRepo.UpdateFields(ctx, orderID, map[string]any{
				"status": -1, // cancelled
			}); err != nil {
				return apperrors.ErrDatabaseError
			}

			order.Status = -1

			// Invalidate cache
			_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("id:%d", orderID))
			_ = s.smartCache.Invalidate(ctx, fmt.Sprintf("no:%s", order.OrderNo))

			orderResp = toOrderResponse(order, items)
			return nil
		})
	})

	if err != nil {
		return nil, err
	}

	s.logger.Info("order cancelled", zap.Uint("order_id", orderID))
	return orderResp, nil
}

// List retrieves orders with filters and pagination
func (s *OrderService) List(ctx context.Context, req *ListOrderRequest) (*repository.PageResult[*OrderResponse], error) {
	var opts []repository.QueryOption

	if req.UserID != nil {
		opts = append(opts, repository.WhereEqual("user_id", *req.UserID))
	}

	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	orderField := "created_at"
	if req.OrderBy != "" {
		allowedFields := map[string]bool{
			"id": true, "created_at": true, "updated_at": true, "total": true, "status": true,
		}
		if allowedFields[req.OrderBy] {
			orderField = req.OrderBy
		}
	}
	opts = append(opts, repository.OrderBy(orderField, req.Desc))

	result, err := s.orderRepo.GetPage(ctx, req.Page, req.PageSize, opts...)
	if err != nil {
		s.logger.Error("failed to list orders", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return &repository.PageResult[*OrderResponse]{
		List:     toOrderResponseList(result.List),
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// generateOrderNo generates a unique order number
func generateOrderNo() string {
	return fmt.Sprintf("ORD%s%s", time.Now().Format("20060102150405"), uuid.New().String()[:8])
}

// ===== 条件查询 =====

// SearchOrderRequest 订单条件查询请求
type SearchOrderRequest struct {
	OrderNo      string   `form:"order_no" json:"order_no"`             // 精确匹配订单号
	UserID       *uint    `form:"user_id" json:"user_id"`               // 用户ID
	Status       *int8    `form:"status" json:"status"`                 // 状态筛选
	MinTotal     *float64 `form:"min_total" json:"min_total"`           // 最低金额
	MaxTotal     *float64 `form:"max_total" json:"max_total"`           // 最高金额
	IsPaid       *bool    `form:"is_paid" json:"is_paid"`               // 是否已支付
	StartTime    string   `form:"start_time" json:"start_time"`         // 创建时间起始
	EndTime      string   `form:"end_time" json:"end_time"`             // 创建时间截止
	PayStartTime string   `form:"pay_start_time" json:"pay_start_time"` // 支付时间起始
	PayEndTime   string   `form:"pay_end_time" json:"pay_end_time"`     // 支付时间截止
}

// Search 按条件查询所有订单（不分页）
func (s *OrderService) Search(ctx context.Context, req *SearchOrderRequest) ([]*OrderResponse, error) {
	var opts []repository.QueryOption

	// 精确匹配订单号
	if req.OrderNo != "" {
		opts = append(opts, repository.WhereEqual("order_no", req.OrderNo))
	}

	// 用户ID筛选
	if req.UserID != nil {
		opts = append(opts, repository.WhereEqual("user_id", *req.UserID))
	}

	// 状态筛选
	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	// 金额范围
	if req.MinTotal != nil {
		opts = append(opts, repository.Where("total >= ?", *req.MinTotal))
	}
	if req.MaxTotal != nil {
		opts = append(opts, repository.Where("total <= ?", *req.MaxTotal))
	}

	// 是否已支付
	if req.IsPaid != nil {
		if *req.IsPaid {
			opts = append(opts, repository.WhereNotNull("pay_time"))
		} else {
			opts = append(opts, repository.WhereNull("pay_time"))
		}
	}

	// 创建时间范围
	if req.StartTime != "" {
		opts = append(opts, repository.Where("created_at >= ?", req.StartTime+" 00:00:00"))
	}
	if req.EndTime != "" {
		opts = append(opts, repository.Where("created_at <= ?", req.EndTime+" 23:59:59"))
	}

	// 支付时间范围
	if req.PayStartTime != "" {
		opts = append(opts, repository.Where("pay_time >= ?", req.PayStartTime+" 00:00:00"))
	}
	if req.PayEndTime != "" {
		opts = append(opts, repository.Where("pay_time <= ?", req.PayEndTime+" 23:59:59"))
	}

	opts = append(opts, repository.OrderBy("created_at", true))

	orders, err := s.orderRepo.GetAll(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to search orders", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toOrderResponseList(orders), nil
}

// GetUserOrders 获取用户所有订单
func (s *OrderService) GetUserOrders(ctx context.Context, userID uint) ([]*OrderResponse, error) {
	orders, err := s.orderRepo.GetAll(ctx,
		repository.WhereEqual("user_id", userID),
		repository.OrderBy("created_at", true),
	)
	if err != nil {
		s.logger.Error("failed to get user orders", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toOrderResponseList(orders), nil
}

// GetPendingOrders 获取所有待支付订单
func (s *OrderService) GetPendingOrders(ctx context.Context) ([]*OrderResponse, error) {
	orders, err := s.orderRepo.GetAll(ctx,
		repository.WhereEqual("status", 0), // pending
		repository.OrderBy("created_at", true),
	)
	if err != nil {
		s.logger.Error("failed to get pending orders", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toOrderResponseList(orders), nil
}
