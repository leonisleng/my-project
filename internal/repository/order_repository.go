package repository

import (
	"context"

	"gorm.io/gorm"

	"my-project/internal/model"
)

// OrderRepository handles order data operations
type OrderRepository struct {
	*BaseRepository[model.Order]
}

// NewOrderRepository creates a new OrderRepository
func NewOrderRepository(db *gorm.DB) *OrderRepository {
	return &OrderRepository{
		BaseRepository: NewBaseRepository[model.Order](db),
	}
}

// GetByOrderNo retrieves an order by order number
func (r *OrderRepository) GetByOrderNo(ctx context.Context, orderNo string) (*model.Order, error) {
	return r.GetOne(ctx, WhereEqual("order_no", orderNo))
}

// GetUserOrders retrieves orders for a user with pagination
func (r *OrderRepository) GetUserOrders(ctx context.Context, userID uint, page, pageSize int) (*PageResult[model.Order], error) {
	return r.GetPage(ctx, page, pageSize,
		WhereEqual("user_id", userID),
		OrderBy("created_at", true),
	)
}

// OrderItemRepository handles order item data operations
type OrderItemRepository struct {
	*BaseRepository[model.OrderItem]
}

// NewOrderItemRepository creates a new OrderItemRepository
func NewOrderItemRepository(db *gorm.DB) *OrderItemRepository {
	return &OrderItemRepository{
		BaseRepository: NewBaseRepository[model.OrderItem](db),
	}
}

// GetByOrderID retrieves order items by order ID
func (r *OrderItemRepository) GetByOrderID(ctx context.Context, orderID uint) ([]model.OrderItem, error) {
	return r.GetAll(ctx, WhereEqual("order_id", orderID))
}

// GetByOrderIDs retrieves order items by multiple order IDs (批量)
func (r *OrderItemRepository) GetByOrderIDs(ctx context.Context, orderIDs []uint) ([]model.OrderItem, error) {
	if len(orderIDs) == 0 {
		return []model.OrderItem{}, nil
	}
	return r.GetAll(ctx, WhereIn("order_id", orderIDs))
}

// GetMapByOrderIDs retrieves order items grouped by order ID
func (r *OrderItemRepository) GetMapByOrderIDs(ctx context.Context, orderIDs []uint) (map[uint][]model.OrderItem, error) {
	items, err := r.GetByOrderIDs(ctx, orderIDs)
	if err != nil {
		return nil, err
	}

	result := make(map[uint][]model.OrderItem)
	for _, item := range items {
		result[item.OrderID] = append(result[item.OrderID], item)
	}
	return result, nil
}
