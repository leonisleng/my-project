package repository

import (
	"context"

	"gorm.io/gorm"

	"my-project/internal/model"
)

// ArticleRepository handles article data operations
type ArticleRepository struct {
	*BaseRepository[model.Article]
}

// NewArticleRepository creates a new ArticleRepository
func NewArticleRepository(db *gorm.DB) *ArticleRepository {
	return &ArticleRepository{
		BaseRepository: NewBaseRepository[model.Article](db),
	}
}

// -------- 预加载查询方法 --------

// GetByIDWithAuthor 获取文章并预加载作者
func (r *ArticleRepository) GetByIDWithAuthor(ctx context.Context, id uint) (*model.Article, error) {
	return r.GetByID(ctx, id, Preload("Author"))
}

// GetByIDWithCategory 获取文章并预加载分类
func (r *ArticleRepository) GetByIDWithCategory(ctx context.Context, id uint) (*model.Article, error) {
	return r.GetByID(ctx, id, Preload("Category"))
}

// GetByIDWithTags 获取文章并预加载标签
func (r *ArticleRepository) GetByIDWithTags(ctx context.Context, id uint) (*model.Article, error) {
	return r.GetByID(ctx, id, Preload("Tags"))
}

// GetByIDWithAll 获取文章并预加载所有关联（作者 + 分类 + 标签）
func (r *ArticleRepository) GetByIDWithAll(ctx context.Context, id uint) (*model.Article, error) {
	return r.GetByID(ctx, id,
		Preload("Author"),
		Preload("Category"),
		Preload("Tags"),
	)
}

// GetPublishedWithAll 获取已发布文章列表（带所有关联）
func (r *ArticleRepository) GetPublishedWithAll(ctx context.Context, page, pageSize int) (*PageResult[model.Article], error) {
	return r.GetPage(ctx, page, pageSize,
		WhereEqual("status", 1), // 已发布
		Preload("Author"),
		Preload("Category"),
		Preload("Tags"),
		OrderBy("created_at", true),
	)
}

// GetByCategoryWithAll 按分类获取文章列表（带所有关联）
func (r *ArticleRepository) GetByCategoryWithAll(ctx context.Context, categoryID uint, page, pageSize int) (*PageResult[model.Article], error) {
	return r.GetPage(ctx, page, pageSize,
		WhereEqual("category_id", categoryID),
		WhereEqual("status", 1),
		Preload("Author"),
		Preload("Category"),
		Preload("Tags"),
		OrderBy("created_at", true),
	)
}

// GetByAuthorWithAll 按作者获取文章列表（带所有关联）
func (r *ArticleRepository) GetByAuthorWithAll(ctx context.Context, authorID uint, page, pageSize int) (*PageResult[model.Article], error) {
	return r.GetPage(ctx, page, pageSize,
		WhereEqual("author_id", authorID),
		Preload("Author"),
		Preload("Category"),
		Preload("Tags"),
		OrderBy("created_at", true),
	)
}

// -------- 条件预加载（只加载符合条件的关联数据）--------

// GetByIDWithActiveTags 获取文章并只预加载有效标签
func (r *ArticleRepository) GetByIDWithActiveTags(ctx context.Context, id uint) (*model.Article, error) {
	return r.GetByID(ctx, id,
		Preload("Author"),
		Preload("Category"),
		// 条件预加载：只加载未删除的标签
		Preload("Tags", "deleted_at IS NULL"),
	)
}

// -------- 选择性预加载（只加载部分字段）--------

// GetListWithAuthorName 获取文章列表，只预加载作者的部分字段
func (r *ArticleRepository) GetListWithAuthorName(ctx context.Context, page, pageSize int) (*PageResult[model.Article], error) {
	return r.GetPage(ctx, page, pageSize,
		WhereEqual("status", 1),
		// 只选择作者的 id, username, nickname 字段
		Preload("Author", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "username", "nickname", "avatar")
		}),
		Preload("Category"),
		OrderBy("created_at", true),
	)
}

// -------- 按标签查询（多对多）--------

// GetByTagID 按标签获取文章列表
func (r *ArticleRepository) GetByTagID(ctx context.Context, tagID uint, page, pageSize int) (*PageResult[model.Article], error) {
	var articles []model.Article
	var total int64

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	db := r.DB().WithContext(ctx).Model(&model.Article{}).
		Joins("JOIN article_tags ON articles.id = article_tags.article_id").
		Where("article_tags.tag_id = ?", tagID).
		Where("articles.status = ?", 1)

	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}

	offset := (page - 1) * pageSize
	if err := db.Offset(offset).Limit(pageSize).
		Preload("Author").
		Preload("Category").
		Preload("Tags").
		Order("articles.created_at DESC").
		Find(&articles).Error; err != nil {
		return nil, err
	}

	return &PageResult[model.Article]{
		List:     articles,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// -------- 搜索（带预加载）--------

// SearchWithAll 搜索文章（标题/内容）并预加载所有关联
func (r *ArticleRepository) SearchWithAll(ctx context.Context, keyword string, page, pageSize int) (*PageResult[model.Article], error) {
	return r.GetPage(ctx, page, pageSize,
		Where("title LIKE ? OR content LIKE ?", "%"+keyword+"%", "%"+keyword+"%"),
		WhereEqual("status", 1),
		Preload("Author"),
		Preload("Category"),
		Preload("Tags"),
		OrderBy("created_at", true),
	)
}

// CategoryRepository handles category data operations
type CategoryRepository struct {
	*BaseRepository[model.Category]
}

func NewCategoryRepository(db *gorm.DB) *CategoryRepository {
	return &CategoryRepository{
		BaseRepository: NewBaseRepository[model.Category](db),
	}
}

// TagRepository handles tag data operations
type TagRepository struct {
	*BaseRepository[model.Tag]
}

func NewTagRepository(db *gorm.DB) *TagRepository {
	return &TagRepository{
		BaseRepository: NewBaseRepository[model.Tag](db),
	}
}

// GetByIDs retrieves tags by IDs
func (r *TagRepository) GetByIDs(ctx context.Context, ids []uint) ([]model.Tag, error) {
	if len(ids) == 0 {
		return []model.Tag{}, nil
	}
	return r.GetAll(ctx, WhereIn("id", ids))
}
