package provider

import (
	"go.uber.org/zap"
	"gorm.io/gorm"

	"my-project/internal/config"
	"my-project/internal/database"
)

// NewDatabase creates a new database connection
func NewDatabase(cfg *config.Config, logger *zap.Logger) (*gorm.DB, error) {
	return database.Init(&cfg.Database, logger)
}
