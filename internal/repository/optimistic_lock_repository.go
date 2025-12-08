package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"my-project/internal/model"
)

var (
	// ErrOptimisticLock is returned when an optimistic lock conflict occurs
	ErrOptimisticLock = errors.New("optimistic lock: concurrent modification detected")
	// ErrRecordNotFound is returned when the record is not found
	ErrRecordNotFound = errors.New("optimistic lock: record not found")
)

// OptimisticLockRepository provides CRUD operations with optimistic locking
// T must embed model.OptimisticLockModel
type OptimisticLockRepository[T model.VersionedEntity] struct {
	db *gorm.DB
}

// NewOptimisticLockRepository creates a new OptimisticLockRepository
func NewOptimisticLockRepository[T model.VersionedEntity](db *gorm.DB) *OptimisticLockRepository[T] {
	return &OptimisticLockRepository[T]{db: db}
}

// DB returns the underlying database connection
func (r *OptimisticLockRepository[T]) DB() *gorm.DB {
	return r.db
}

// Create creates a new record with initial version
func (r *OptimisticLockRepository[T]) Create(ctx context.Context, entity T) error {
	entity.SetVersion(1)
	return r.db.WithContext(ctx).Create(entity).Error
}

// Update updates a record with optimistic locking
// Returns ErrOptimisticLock if the version has changed (concurrent modification)
func (r *OptimisticLockRepository[T]) Update(ctx context.Context, entity T) error {
	currentVersion := entity.GetVersion()
	newVersion := currentVersion + 1

	result := r.db.WithContext(ctx).
		Model(entity).
		Where("id = ? AND version = ?", entity.GetID(), currentVersion).
		Updates(map[string]any{
			"version": newVersion,
		})

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to update: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	entity.SetVersion(newVersion)
	return nil
}

// UpdateFields updates specific fields with optimistic locking
func (r *OptimisticLockRepository[T]) UpdateFields(ctx context.Context, entity T, fields map[string]any) error {
	currentVersion := entity.GetVersion()
	newVersion := currentVersion + 1

	// Add version to the update fields
	fields["version"] = newVersion

	result := r.db.WithContext(ctx).
		Model(entity).
		Where("id = ? AND version = ?", entity.GetID(), currentVersion).
		Updates(fields)

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to update: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	entity.SetVersion(newVersion)
	return nil
}

// UpdateWithRetry updates a record with optimistic locking and automatic retry
// The updateFn receives the current entity and should modify it in place
// maxRetries specifies the maximum number of retry attempts
func (r *OptimisticLockRepository[T]) UpdateWithRetry(ctx context.Context, id uint, maxRetries int, updateFn func(entity T) error) error {
	for i := 0; i <= maxRetries; i++ {
		// Fetch the latest version
		entity, err := r.GetByID(ctx, id)
		if err != nil {
			return err
		}

		// Apply the update
		if err := updateFn(entity); err != nil {
			return fmt.Errorf("optimistic lock: update function failed: %w", err)
		}

		// Try to save with optimistic locking
		err = r.Save(ctx, entity)
		if err == nil {
			return nil // Success
		}

		if !errors.Is(err, ErrOptimisticLock) {
			return err // Unexpected error
		}

		// Optimistic lock failed, retry
		if i == maxRetries {
			return ErrOptimisticLock
		}
	}

	return ErrOptimisticLock
}

// Save saves all fields of the entity with optimistic locking
func (r *OptimisticLockRepository[T]) Save(ctx context.Context, entity T) error {
	currentVersion := entity.GetVersion()
	newVersion := currentVersion + 1

	// Use raw SQL for more control
	result := r.db.WithContext(ctx).
		Model(entity).
		Where("id = ? AND version = ?", entity.GetID(), currentVersion).
		Update("version", newVersion)

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to save: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	// Now save other fields
	entity.SetVersion(newVersion)
	return r.db.WithContext(ctx).Save(entity).Error
}

// GetByID retrieves a record by ID
func (r *OptimisticLockRepository[T]) GetByID(ctx context.Context, id uint) (T, error) {
	var entity T
	if err := r.db.WithContext(ctx).First(&entity, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity, ErrRecordNotFound
		}
		return entity, fmt.Errorf("optimistic lock: failed to get by id: %w", err)
	}
	return entity, nil
}

// Delete deletes a record with optimistic locking
func (r *OptimisticLockRepository[T]) Delete(ctx context.Context, entity T) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND version = ?", entity.GetID(), entity.GetVersion()).
		Delete(entity)

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to delete: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	return nil
}

// CompareAndSwap atomically compares the current value and swaps if matched
// Useful for specific field updates like stock decrement
func (r *OptimisticLockRepository[T]) CompareAndSwap(ctx context.Context, id uint, field string, expectedValue, newValue any, currentVersion int) error {
	newVersion := currentVersion + 1

	result := r.db.WithContext(ctx).
		Model(new(T)).
		Where("id = ? AND version = ? AND "+field+" = ?", id, currentVersion, expectedValue).
		Updates(map[string]any{
			field:     newValue,
			"version": newVersion,
		})

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to compare and swap: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	return nil
}

// IncrementField atomically increments a numeric field with optimistic locking
func (r *OptimisticLockRepository[T]) IncrementField(ctx context.Context, id uint, field string, delta int, currentVersion int) error {
	newVersion := currentVersion + 1

	result := r.db.WithContext(ctx).
		Model(new(T)).
		Where("id = ? AND version = ?", id, currentVersion).
		Updates(map[string]any{
			field:     gorm.Expr(field+" + ?", delta),
			"version": newVersion,
		})

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to increment: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	return nil
}

// DecrementWithFloor atomically decrements a field but ensures it doesn't go below floor
// Useful for stock decrement where stock >= 0
func (r *OptimisticLockRepository[T]) DecrementWithFloor(ctx context.Context, id uint, field string, delta int, floor int, currentVersion int) error {
	newVersion := currentVersion + 1

	result := r.db.WithContext(ctx).
		Model(new(T)).
		Where("id = ? AND version = ? AND "+field+" >= ?", id, currentVersion, delta+floor).
		Updates(map[string]any{
			field:     gorm.Expr(field+" - ?", delta),
			"version": newVersion,
		})

	if result.Error != nil {
		return fmt.Errorf("optimistic lock: failed to decrement: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrOptimisticLock
	}

	return nil
}
