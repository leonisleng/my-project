package repository

import (
	"context"

	"gorm.io/gorm"

	"my-project/internal/model"
)

// ProductRepository handles product data operations
type ProductRepository struct {
	*BaseRepository[model.Product]
}

// NewProductRepository creates a new ProductRepository
func NewProductRepository(db *gorm.DB) *ProductRepository {
	return &ProductRepository{
		BaseRepository: NewBaseRepository[model.Product](db),
	}
}

// GetByIDs retrieves products by IDs (批量查询)
func (r *ProductRepository) GetByIDs(ctx context.Context, ids []uint) ([]model.Product, error) {
	if len(ids) == 0 {
		return []model.Product{}, nil
	}
	return r.GetAll(ctx, WhereIn("id", ids))
}

// GetMapByIDs retrieves products by IDs and returns as map (方便关联)
func (r *ProductRepository) GetMapByIDs(ctx context.Context, ids []uint) (map[uint]*model.Product, error) {
	products, err := r.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	result := make(map[uint]*model.Product, len(products))
	for i := range products {
		result[products[i].ID] = &products[i]
	}
	return result, nil
}
