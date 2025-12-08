package provider

import (
	"go.uber.org/zap"

	"my-project/internal/config"
	"my-project/internal/logger"
)

// NewLogger creates a new logger instance
func NewLogger(cfg *config.Config) (*zap.Logger, error) {
	return logger.Init(&cfg.Log)
}
