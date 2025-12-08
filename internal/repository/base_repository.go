package repository

import (
	"context"

	"gorm.io/gorm"
)

// QueryOption defines query options
type QueryOption func(*gorm.DB) *gorm.DB

// Where adds a where condition
func Where(query string, args ...any) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(query, args...)
	}
}

// WhereEqual adds an equal condition
func WhereEqual(field string, value any) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(field+" = ?", value)
	}
}

// WhereIn adds an IN condition
func WhereIn(field string, values any) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(field+" IN ?", values)
	}
}

// WhereLike adds a LIKE condition
func WhereLike(field string, value string) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(field+" LIKE ?", "%"+value+"%")
	}
}

// WhereBetween adds a BETWEEN condition
func WhereBetween(field string, start, end any) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(field+" BETWEEN ? AND ?", start, end)
	}
}

// WhereNotNull adds a NOT NULL condition
func WhereNotNull(field string) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(field + " IS NOT NULL")
	}
}

// WhereNull adds a NULL condition
func WhereNull(field string) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(field + " IS NULL")
	}
}

// OrderBy adds an order by clause
func OrderBy(field string, desc bool) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		order := field
		if desc {
			order += " DESC"
		}
		return db.Order(order)
	}
}

// Select specifies fields to select
func Select(fields ...string) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Select(fields)
	}
}

// Preload preloads associations
func Preload(association string, args ...any) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload(association, args...)
	}
}

// Joins adds a join clause
func Joins(query string, args ...any) QueryOption {
	return func(db *gorm.DB) *gorm.DB {
		return db.Joins(query, args...)
	}
}

// PageResult represents a paginated result
type PageResult[T any] struct {
	List     []T   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// BaseRepository provides common CRUD operations
type BaseRepository[T any] struct {
	db *gorm.DB
}

// NewBaseRepository creates a new BaseRepository
func NewBaseRepository[T any](db *gorm.DB) *BaseRepository[T] {
	return &BaseRepository[T]{db: db}
}

// DB returns the underlying database connection
func (r *BaseRepository[T]) DB() *gorm.DB {
	return r.db
}

// applyOptions applies query options to db
func (r *BaseRepository[T]) applyOptions(db *gorm.DB, opts ...QueryOption) *gorm.DB {
	for _, opt := range opts {
		db = opt(db)
	}
	return db
}

// Create creates a new record
func (r *BaseRepository[T]) Create(ctx context.Context, entity *T) error {
	return r.db.WithContext(ctx).Create(entity).Error
}

// CreateBatch creates multiple records
func (r *BaseRepository[T]) CreateBatch(ctx context.Context, entities []T) error {
	return r.db.WithContext(ctx).Create(&entities).Error
}

// Update updates a record
func (r *BaseRepository[T]) Update(ctx context.Context, entity *T) error {
	return r.db.WithContext(ctx).Save(entity).Error
}

// UpdateFields updates specific fields
func (r *BaseRepository[T]) UpdateFields(ctx context.Context, id any, fields map[string]any) error {
	var entity T
	return r.db.WithContext(ctx).Model(&entity).Where("id = ?", id).Updates(fields).Error
}

// Delete soft deletes a record by ID
func (r *BaseRepository[T]) Delete(ctx context.Context, id any) error {
	var entity T
	return r.db.WithContext(ctx).Delete(&entity, id).Error
}

// DeleteByCondition deletes records by condition
func (r *BaseRepository[T]) DeleteByCondition(ctx context.Context, opts ...QueryOption) error {
	var entity T
	db := r.applyOptions(r.db.WithContext(ctx), opts...)
	return db.Delete(&entity).Error
}

// GetByID retrieves a record by ID
func (r *BaseRepository[T]) GetByID(ctx context.Context, id any, opts ...QueryOption) (*T, error) {
	var entity T
	db := r.applyOptions(r.db.WithContext(ctx), opts...)
	if err := db.First(&entity, id).Error; err != nil {
		return nil, err
	}
	return &entity, nil
}

// GetOne retrieves a single record by conditions
func (r *BaseRepository[T]) GetOne(ctx context.Context, opts ...QueryOption) (*T, error) {
	var entity T
	db := r.applyOptions(r.db.WithContext(ctx), opts...)
	if err := db.First(&entity).Error; err != nil {
		return nil, err
	}
	return &entity, nil
}

// GetAll retrieves all records matching conditions
func (r *BaseRepository[T]) GetAll(ctx context.Context, opts ...QueryOption) ([]T, error) {
	var entities []T
	db := r.applyOptions(r.db.WithContext(ctx), opts...)
	if err := db.Find(&entities).Error; err != nil {
		return nil, err
	}
	return entities, nil
}

// GetPage retrieves records with pagination
func (r *BaseRepository[T]) GetPage(ctx context.Context, page, pageSize int, opts ...QueryOption) (*PageResult[T], error) {
	var entities []T
	var total int64

	// Normalize pagination
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	db := r.applyOptions(r.db.WithContext(ctx).Model(new(T)), opts...)

	// Count total
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}

	// Get records
	offset := (page - 1) * pageSize
	if err := db.Offset(offset).Limit(pageSize).Find(&entities).Error; err != nil {
		return nil, err
	}

	return &PageResult[T]{
		List:     entities,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// Count counts records matching conditions
func (r *BaseRepository[T]) Count(ctx context.Context, opts ...QueryOption) (int64, error) {
	var count int64
	db := r.applyOptions(r.db.WithContext(ctx).Model(new(T)), opts...)
	if err := db.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// Exists checks if any record exists matching conditions
func (r *BaseRepository[T]) Exists(ctx context.Context, opts ...QueryOption) (bool, error) {
	count, err := r.Count(ctx, opts...)
	return count > 0, err
}

// Transaction executes a function within a transaction
func (r *BaseRepository[T]) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}
