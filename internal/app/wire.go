//go:build wireinject
// +build wireinject

package app

import (
	"github.com/google/wire"

	"my-project/internal/config"
	"my-project/internal/provider"
)

// InitApp initializes the application with all dependencies
func InitApp(cfg *config.Config) (*App, error) {
	wire.Build(
		provider.InfraSet,
		provider.ConcurrencySet,
		provider.UserSet,
		provider.ProductSet,
		provider.OrderSet,
		provider.AuthSet,
		NewApp,
	)
	return nil, nil
}
