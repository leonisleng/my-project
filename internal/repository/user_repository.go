package repository

import (
	"context"

	"gorm.io/gorm"

	"my-project/internal/model"
)

// UserRepository handles user data operations
type UserRepository struct {
	*BaseRepository[model.User]
}

// NewUserRepository creates a new UserRepository
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{
		BaseRepository: NewBaseRepository[model.User](db),
	}
}

// GetByUsername retrieves a user by username
func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	return r.GetOne(ctx, WhereEqual("username", username))
}

// GetByEmail retrieves a user by email
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	return r.GetOne(ctx, WhereEqual("email", email))
}

// ExistsByUsername checks if a user with the given username exists
func (r *UserRepository) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	return r.Exists(ctx, WhereEqual("username", username))
}

// ExistsByEmail checks if a user with the given email exists
func (r *UserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	return r.Exists(ctx, WhereEqual("email", email))
}

// SearchByKeyword searches users by username or email
func (r *UserRepository) SearchByKeyword(ctx context.Context, keyword string, page, pageSize int) (*PageResult[model.User], error) {
	return r.GetPage(ctx, page, pageSize,
		Where("username LIKE ? OR email LIKE ?", "%"+keyword+"%", "%"+keyword+"%"),
		OrderBy("created_at", true),
	)
}

// GetActiveUsers retrieves active users
func (r *UserRepository) GetActiveUsers(ctx context.Context, page, pageSize int) (*PageResult[model.User], error) {
	return r.GetPage(ctx, page, pageSize,
		WhereEqual("status", 1),
		OrderBy("created_at", true),
	)
}
