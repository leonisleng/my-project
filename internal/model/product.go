package model

// Product represents a product in the system
type Product struct {
	BaseModel
	Name        string  `gorm:"size:100;not null" json:"name"`
	Description string  `gorm:"size:500" json:"description"`
	Price       float64 `gorm:"not null" json:"price"`
	Stock       int     `gorm:"default:0" json:"stock"`
	Status      int8    `gorm:"default:1" json:"status"` // 1: active, 0: inactive
}

func (Product) TableName() string {
	return "products"
}

// VersionedProduct is a product with optimistic locking support
// Use this for scenarios where concurrent updates are common (e.g., stock decrement)
type VersionedProduct struct {
	OptimisticLockModel
	Name        string  `gorm:"size:100;not null" json:"name"`
	Description string  `gorm:"size:500" json:"description"`
	Price       float64 `gorm:"not null" json:"price"`
	Stock       int     `gorm:"default:0" json:"stock"`
	Status      int8    `gorm:"default:1" json:"status"` // 1: active, 0: inactive
}

func (VersionedProduct) TableName() string {
	return "versioned_products"
}
