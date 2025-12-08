package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"my-project/internal/idempotent"
	"my-project/internal/lock"
	"my-project/internal/model"
	"my-project/internal/repository"
)

// Common errors
var (
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrProductNotFound   = errors.New("product not found")
	ErrOrderExists       = errors.New("order already exists")
)

// InventoryService demonstrates how to use concurrency control components
// in a typical e-commerce inventory management scenario
type InventoryService struct {
	db          *gorm.DB
	locker      *lock.Locker
	idempotent  *idempotent.Handler
	productRepo *repository.OptimisticLockRepository[*model.VersionedProduct]
}

// NewInventoryService creates a new InventoryService
func NewInventoryService(
	db *gorm.DB,
	locker *lock.Locker,
	idempotent *idempotent.Handler,
) *InventoryService {
	return &InventoryService{
		db:          db,
		locker:      locker,
		idempotent:  idempotent,
		productRepo: repository.NewOptimisticLockRepository[*model.VersionedProduct](db),
	}
}

// ===== 场景1: 使用分布式锁防止重复下单 =====

// PlaceOrderWithLock places an order using distributed lock
// This prevents the same user from placing duplicate orders simultaneously
func (s *InventoryService) PlaceOrderWithLock(ctx context.Context, userID uint, productID uint, quantity int) (*model.Order, error) {
	// Create a lock key based on user and product
	lockKey := fmt.Sprintf("order:user:%d:product:%d", userID, productID)

	var order *model.Order

	// Use WithLock for automatic lock management
	err := s.locker.WithLock(ctx, lockKey, 30*time.Second, func() error {
		// Check if user already has a pending order for this product
		// (This is just an example - real logic would be more complex)

		// Deduct stock and create order
		var err error
		order, err = s.createOrder(ctx, userID, productID, quantity)
		return err
	})

	if err != nil {
		if errors.Is(err, lock.ErrLockNotAcquired) {
			return nil, fmt.Errorf("please wait, your previous order is being processed")
		}
		return nil, err
	}

	return order, nil
}

// ===== 场景2: 使用幂等性组件防止重复支付 =====

// PayOrderIdempotent processes payment with idempotency
// Using order ID + payment method as idempotency key ensures the same payment
// is only processed once, even if the request is retried
func (s *InventoryService) PayOrderIdempotent(ctx context.Context, orderID uint, paymentMethod string, amount float64) (*PaymentResult, error) {
	// Create idempotency key based on order and payment method
	idempotencyKey := fmt.Sprintf("payment:%d:%s", orderID, paymentMethod)

	result, err := s.idempotent.Execute(ctx, idempotencyKey, func() (any, error) {
		// Process the actual payment
		return s.processPayment(ctx, orderID, paymentMethod, amount)
	})

	if err != nil {
		if errors.Is(err, idempotent.ErrRequestInProgress) {
			return nil, fmt.Errorf("payment is being processed, please wait")
		}
		if errors.Is(err, idempotent.ErrDuplicateRequest) {
			// Return the previous result instead of error
			var prevResult PaymentResult
			if err := s.idempotent.GetResult(ctx, idempotencyKey, &prevResult); err == nil {
				return &prevResult, nil
			}
		}
		return nil, err
	}

	// Result is json.RawMessage, need to decode
	if paymentResult, ok := result.(*PaymentResult); ok {
		return paymentResult, nil
	}

	return nil, fmt.Errorf("unexpected result type")
}

// PaymentResult represents the result of a payment
type PaymentResult struct {
	TransactionID string    `json:"transaction_id"`
	OrderID       uint      `json:"order_id"`
	Amount        float64   `json:"amount"`
	Status        string    `json:"status"`
	PaidAt        time.Time `json:"paid_at"`
}

// ===== 场景3: 使用乐观锁扣减库存 =====

// DeductStockOptimistic deducts stock using optimistic locking
// This is suitable for moderate concurrency scenarios
func (s *InventoryService) DeductStockOptimistic(ctx context.Context, productID uint, quantity int) error {
	// Use UpdateWithRetry for automatic retry on conflicts
	return s.productRepo.UpdateWithRetry(ctx, productID, 3, func(product *model.VersionedProduct) error {
		if product.Stock < quantity {
			return ErrInsufficientStock
		}
		product.Stock -= quantity
		return nil
	})
}

// DeductStockWithFloor deducts stock using optimistic lock with floor check
// This is more efficient as it does the check in a single SQL query
func (s *InventoryService) DeductStockWithFloor(ctx context.Context, productID uint, quantity int) error {
	// First get the current version
	product, err := s.productRepo.GetByID(ctx, productID)
	if err != nil {
		if errors.Is(err, repository.ErrRecordNotFound) {
			return ErrProductNotFound
		}
		return err
	}

	// Deduct with floor check (stock cannot go below 0)
	err = s.productRepo.DecrementWithFloor(ctx, productID, "stock", quantity, 0, product.GetVersion())
	if err != nil {
		if errors.Is(err, repository.ErrOptimisticLock) {
			// Could be version conflict or insufficient stock
			// In production, you might want to retry or check the actual reason
			return fmt.Errorf("failed to deduct stock: concurrent modification or insufficient stock")
		}
		return err
	}

	return nil
}

// ===== 场景4: 组合使用 - 完整的下单流程 =====

// PlaceOrderComplete demonstrates a complete order placement flow
// combining distributed lock, idempotency, and optimistic locking
func (s *InventoryService) PlaceOrderComplete(ctx context.Context, orderNo string, userID uint, items []OrderItem) (*model.Order, error) {
	// Step 1: Use idempotency to prevent duplicate orders with same orderNo
	result, err := s.idempotent.Execute(ctx, "order:"+orderNo, func() (any, error) {
		// Step 2: Use distributed lock to prevent race conditions per user
		lockKey := fmt.Sprintf("user:order:%d", userID)

		var order *model.Order
		lockErr := s.locker.WithLockRetry(ctx, lockKey, 30*time.Second, 100*time.Millisecond, 5, func() error {
			// Step 3: Use transaction for atomicity
			return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				// Step 4: Use optimistic locking to deduct stock for each item
				for _, item := range items {
					productRepo := repository.NewOptimisticLockRepository[*model.VersionedProduct](tx)

					err := productRepo.UpdateWithRetry(ctx, item.ProductID, 3, func(product *model.VersionedProduct) error {
						if product.Stock < item.Quantity {
							return fmt.Errorf("insufficient stock for product %d", item.ProductID)
						}
						product.Stock -= item.Quantity
						return nil
					})
					if err != nil {
						return err
					}
				}

				// Create the order
				order = &model.Order{
					OrderNo: orderNo,
					UserID:  userID,
					Total:   calculateTotal(items),
					Status:  1, // pending
				}
				if err := tx.Create(order).Error; err != nil {
					return err
				}

				// Create order items
				for _, item := range items {
					orderItem := &model.OrderItem{
						OrderID:   order.ID,
						ProductID: item.ProductID,
						Quantity:  item.Quantity,
						Price:     item.Price,
					}
					if err := tx.Create(orderItem).Error; err != nil {
						return err
					}
				}

				return nil
			})
		})

		if lockErr != nil {
			return nil, lockErr
		}

		return order, nil
	})

	if err != nil {
		return nil, err
	}

	if order, ok := result.(*model.Order); ok {
		return order, nil
	}

	return nil, fmt.Errorf("unexpected result type")
}

// OrderItem represents an item in an order request
type OrderItem struct {
	ProductID uint
	Quantity  int
	Price     float64
}

// Helper functions

func (s *InventoryService) createOrder(ctx context.Context, userID uint, productID uint, quantity int) (*model.Order, error) {
	// Get product
	product, err := s.productRepo.GetByID(ctx, productID)
	if err != nil {
		return nil, err
	}

	// Check and deduct stock
	if product.Stock < quantity {
		return nil, ErrInsufficientStock
	}

	// Create order in transaction
	var order *model.Order
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Deduct stock with optimistic lock
		productRepo := repository.NewOptimisticLockRepository[*model.VersionedProduct](tx)
		if err := productRepo.UpdateWithRetry(ctx, productID, 3, func(p *model.VersionedProduct) error {
			if p.Stock < quantity {
				return ErrInsufficientStock
			}
			p.Stock -= quantity
			return nil
		}); err != nil {
			return err
		}

		// Create order
		order = &model.Order{
			UserID: userID,
			Total:  product.Price * float64(quantity),
			Status: 1,
		}
		return tx.Create(order).Error
	})

	return order, err
}

func (s *InventoryService) processPayment(ctx context.Context, orderID uint, paymentMethod string, amount float64) (*PaymentResult, error) {
	// Simulate payment processing
	// In production, this would call actual payment gateway

	return &PaymentResult{
		TransactionID: fmt.Sprintf("TXN%d%d", orderID, time.Now().Unix()),
		OrderID:       orderID,
		Amount:        amount,
		Status:        "success",
		PaidAt:        time.Now(),
	}, nil
}

func calculateTotal(items []OrderItem) float64 {
	var total float64
	for _, item := range items {
		total += item.Price * float64(item.Quantity)
	}
	return total
}
