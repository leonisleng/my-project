package model

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

// UintSlice 自定义类型，用于存储 []uint 到数据库
type UintSlice []uint

func (s UintSlice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	return json.Marshal(s)
}

func (s *UintSlice) Scan(value any) error {
	if value == nil {
		*s = []uint{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		str, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(str)
	}
	return json.Unmarshal(bytes, s)
}

// Order represents an order in the system
type Order struct {
	BaseModel
	OrderNo    string     `gorm:"size:50;uniqueIndex;not null" json:"order_no"`
	UserID     uint       `gorm:"index;not null" json:"user_id"`
	ProductIDs UintSlice  `gorm:"type:json" json:"product_ids"` // 产品ID列表，存为 JSON
	Status     int8       `gorm:"default:0" json:"status"`      // 0: pending, 1: paid, 2: shipped, 3: completed, -1: cancelled
	Total      float64    `gorm:"not null" json:"total"`
	PayTime    *time.Time `json:"pay_time"`
	Remark     string     `gorm:"size:500" json:"remark"`
}

func (Order) TableName() string {
	return "orders"
}

// OrderItem represents an order item (订单明细)
type OrderItem struct {
	BaseModel
	OrderID   uint    `gorm:"index;not null" json:"order_id"`
	ProductID uint    `gorm:"index;not null" json:"product_id"`
	Quantity  int     `gorm:"not null" json:"quantity"`
	Price     float64 `gorm:"not null" json:"price"` // 下单时的价格快照
}

func (OrderItem) TableName() string {
	return "order_items"
}
