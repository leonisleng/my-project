package service

import (
	"context"

	"go.uber.org/zap"

	"my-project/internal/model"
	"my-project/internal/repository"
	apperrors "my-project/pkg/errors"
)

// OrderService handles order business logic
type OrderService struct {
	orderRepo     *repository.OrderRepository
	orderItemRepo *repository.OrderItemRepository
	productRepo   *repository.ProductRepository
	userRepo      *repository.UserRepository
	logger        *zap.Logger
}

// NewOrderService creates a new OrderService
func NewOrderService(
	orderRepo *repository.OrderRepository,
	orderItemRepo *repository.OrderItemRepository,
	productRepo *repository.ProductRepository,
	userRepo *repository.UserRepository,
	logger *zap.Logger,
) *OrderService {
	return &OrderService{
		orderRepo:     orderRepo,
		orderItemRepo: orderItemRepo,
		productRepo:   productRepo,
		userRepo:      userRepo,
		logger:        logger,
	}
}

// -------- Response DTOs --------

// ProductInfo 产品简要信息
type ProductInfo struct {
	ID    uint    `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

// OrderItemResponse 订单项响应
type OrderItemResponse struct {
	ID        uint         `json:"id"`
	ProductID uint         `json:"product_id"`
	Quantity  int          `json:"quantity"`
	Price     float64      `json:"price"`
	Product   *ProductInfo `json:"product,omitempty"` // 关联的产品信息
}

// UserInfo 用户简要信息
type UserInfo struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
}

// OrderResponse 订单响应
type OrderResponse struct {
	ID         uint                 `json:"id"`
	OrderNo    string               `json:"order_no"`
	UserID     uint                 `json:"user_id"`
	Status     int8                 `json:"status"`
	Total      float64              `json:"total"`
	CreatedAt  string               `json:"created_at"`
	User       *UserInfo            `json:"user,omitempty"`        // 关联的用户信息
	OrderItems []*OrderItemResponse `json:"order_items,omitempty"` // 关联的订单项
}

// -------- 核心方法：关联数据组装 --------

// GetByID 获取订单详情（包含关联数据）
func (s *OrderService) GetByID(ctx context.Context, id uint) (*OrderResponse, error) {
	// 1. 查询订单
	order, err := s.orderRepo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	// 2. 组装关联数据
	return s.assembleOrderResponse(ctx, order, true, true)
}

// GetUserOrders 获取用户订单列表（包含关联数据）
func (s *OrderService) GetUserOrders(ctx context.Context, userID uint, page, pageSize int) (*repository.PageResult[*OrderResponse], error) {
	// 1. 查询订单列表
	result, err := s.orderRepo.GetUserOrders(ctx, userID, page, pageSize)
	if err != nil {
		s.logger.Error("failed to get user orders", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	// 2. 批量组装关联数据
	responses, err := s.assembleOrderListResponse(ctx, result.List, false, true)
	if err != nil {
		return nil, err
	}

	return &repository.PageResult[*OrderResponse]{
		List:     responses,
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// -------- 数据组装方法 --------

// assembleOrderResponse 组装单个订单响应
func (s *OrderService) assembleOrderResponse(ctx context.Context, order *model.Order, withUser, withItems bool) (*OrderResponse, error) {
	resp := &OrderResponse{
		ID:        order.ID,
		OrderNo:   order.OrderNo,
		UserID:    order.UserID,
		Status:    order.Status,
		Total:     order.Total,
		CreatedAt: order.CreatedAt.Format("2006-01-02 15:04:05"),
	}

	// 关联用户
	if withUser {
		user, err := s.userRepo.GetByID(ctx, order.UserID)
		if err == nil && user != nil {
			resp.User = &UserInfo{
				ID:       user.ID,
				Username: user.Username,
				Nickname: user.Nickname,
			}
		}
	}

	// 关联订单项和产品
	if withItems {
		items, err := s.assembleOrderItems(ctx, order.ID)
		if err == nil {
			resp.OrderItems = items
		}
	}

	return resp, nil
}

// assembleOrderListResponse 批量组装订单响应（优化：减少查询次数）
func (s *OrderService) assembleOrderListResponse(ctx context.Context, orders []model.Order, withUser, withItems bool) ([]*OrderResponse, error) {
	if len(orders) == 0 {
		return []*OrderResponse{}, nil
	}

	// 收集所有需要查询的 ID
	orderIDs := make([]uint, len(orders))
	userIDs := make([]uint, 0, len(orders))
	userIDSet := make(map[uint]bool)

	for i, order := range orders {
		orderIDs[i] = order.ID
		if !userIDSet[order.UserID] {
			userIDSet[order.UserID] = true
			userIDs = append(userIDs, order.UserID)
		}
	}

	// 批量查询用户
	var userMap map[uint]*model.User
	if withUser && len(userIDs) > 0 {
		users, err := s.userRepo.GetAll(ctx, repository.WhereIn("id", userIDs))
		if err == nil {
			userMap = make(map[uint]*model.User, len(users))
			for i := range users {
				userMap[users[i].ID] = &users[i]
			}
		}
	}

	// 批量查询订单项
	var orderItemsMap map[uint][]model.OrderItem
	var productMap map[uint]*model.Product
	if withItems {
		// 查询所有订单项
		orderItemsMap, _ = s.orderItemRepo.GetMapByOrderIDs(ctx, orderIDs)

		// 收集所有产品 ID
		productIDSet := make(map[uint]bool)
		for _, items := range orderItemsMap {
			for _, item := range items {
				productIDSet[item.ProductID] = true
			}
		}
		productIDs := make([]uint, 0, len(productIDSet))
		for id := range productIDSet {
			productIDs = append(productIDs, id)
		}

		// 批量查询产品
		if len(productIDs) > 0 {
			productMap, _ = s.productRepo.GetMapByIDs(ctx, productIDs)
		}
	}

	// 组装响应
	responses := make([]*OrderResponse, len(orders))
	for i, order := range orders {
		resp := &OrderResponse{
			ID:        order.ID,
			OrderNo:   order.OrderNo,
			UserID:    order.UserID,
			Status:    order.Status,
			Total:     order.Total,
			CreatedAt: order.CreatedAt.Format("2006-01-02 15:04:05"),
		}

		// 关联用户
		if withUser && userMap != nil {
			if user, ok := userMap[order.UserID]; ok {
				resp.User = &UserInfo{
					ID:       user.ID,
					Username: user.Username,
					Nickname: user.Nickname,
				}
			}
		}

		// 关联订单项
		if withItems && orderItemsMap != nil {
			items := orderItemsMap[order.ID]
			resp.OrderItems = make([]*OrderItemResponse, len(items))
			for j, item := range items {
				itemResp := &OrderItemResponse{
					ID:        item.ID,
					ProductID: item.ProductID,
					Quantity:  item.Quantity,
					Price:     item.Price,
				}
				// 关联产品
				if productMap != nil {
					if product, ok := productMap[item.ProductID]; ok {
						itemResp.Product = &ProductInfo{
							ID:    product.ID,
							Name:  product.Name,
							Price: product.Price,
						}
					}
				}
				resp.OrderItems[j] = itemResp
			}
		}

		responses[i] = resp
	}

	return responses, nil
}

// assembleOrderItems 组装单个订单的订单项
func (s *OrderService) assembleOrderItems(ctx context.Context, orderID uint) ([]*OrderItemResponse, error) {
	// 查询订单项
	items, err := s.orderItemRepo.GetByOrderID(ctx, orderID)
	if err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return []*OrderItemResponse{}, nil
	}

	// 收集产品 ID
	productIDs := make([]uint, len(items))
	for i, item := range items {
		productIDs[i] = item.ProductID
	}

	// 批量查询产品
	productMap, _ := s.productRepo.GetMapByIDs(ctx, productIDs)

	// 组装响应
	responses := make([]*OrderItemResponse, len(items))
	for i, item := range items {
		resp := &OrderItemResponse{
			ID:        item.ID,
			ProductID: item.ProductID,
			Quantity:  item.Quantity,
			Price:     item.Price,
		}
		if productMap != nil {
			if product, ok := productMap[item.ProductID]; ok {
				resp.Product = &ProductInfo{
					ID:    product.ID,
					Name:  product.Name,
					Price: product.Price,
				}
			}
		}
		responses[i] = resp
	}

	return responses, nil
}
