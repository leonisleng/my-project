package service

import (
	"context"

	"go.uber.org/zap"

	"my-project/internal/model"
	"my-project/internal/repository"
	apperrors "my-project/pkg/errors"
)

// ArticleService handles article business logic
type ArticleService struct {
	articleRepo  *repository.ArticleRepository
	categoryRepo *repository.CategoryRepository
	tagRepo      *repository.TagRepository
	logger       *zap.Logger
}

// NewArticleService creates a new ArticleService
func NewArticleService(
	articleRepo *repository.ArticleRepository,
	categoryRepo *repository.CategoryRepository,
	tagRepo *repository.TagRepository,
	logger *zap.Logger,
) *ArticleService {
	return &ArticleService{
		articleRepo:  articleRepo,
		categoryRepo: categoryRepo,
		tagRepo:      tagRepo,
		logger:       logger,
	}
}

// -------- Request/Response DTOs --------

type AuthorInfo struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

type CategoryInfo struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type TagInfo struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type ArticleResponse struct {
	ID        uint          `json:"id"`
	Title     string        `json:"title"`
	Summary   string        `json:"summary"`
	Content   string        `json:"content,omitempty"` // 列表时不返回
	Cover     string        `json:"cover"`
	ViewCount int           `json:"view_count"`
	LikeCount int           `json:"like_count"`
	Status    int8          `json:"status"`
	CreatedAt string        `json:"created_at"`
	Author    *AuthorInfo   `json:"author,omitempty"`
	Category  *CategoryInfo `json:"category,omitempty"`
	Tags      []TagInfo     `json:"tags,omitempty"`
}

type ArticleListRequest struct {
	Page       int    `form:"page" json:"page"`
	PageSize   int    `form:"page_size" json:"page_size"`
	CategoryID *uint  `form:"category_id" json:"category_id"`
	TagID      *uint  `form:"tag_id" json:"tag_id"`
	AuthorID   *uint  `form:"author_id" json:"author_id"`
	Keyword    string `form:"keyword" json:"keyword"`
}

// -------- 转换方法 --------

func toArticleResponse(article *model.Article, withContent bool) *ArticleResponse {
	resp := &ArticleResponse{
		ID:        article.ID,
		Title:     article.Title,
		Summary:   article.Summary,
		Cover:     article.Cover,
		ViewCount: article.ViewCount,
		LikeCount: article.LikeCount,
		Status:    article.Status,
		CreatedAt: article.CreatedAt.Format("2006-01-02 15:04:05"),
	}

	if withContent {
		resp.Content = article.Content
	}

	// 预加载的作者数据
	if article.Author != nil {
		resp.Author = &AuthorInfo{
			ID:       article.Author.ID,
			Username: article.Author.Username,
			Nickname: article.Author.Nickname,
			Avatar:   article.Author.Avatar,
		}
	}

	// 预加载的分类数据
	if article.Category != nil {
		resp.Category = &CategoryInfo{
			ID:   article.Category.ID,
			Name: article.Category.Name,
		}
	}

	// 预加载的标签数据
	if len(article.Tags) > 0 {
		resp.Tags = make([]TagInfo, len(article.Tags))
		for i, tag := range article.Tags {
			resp.Tags[i] = TagInfo{
				ID:   tag.ID,
				Name: tag.Name,
			}
		}
	}

	return resp
}

func toArticleListResponse(articles []model.Article) []*ArticleResponse {
	result := make([]*ArticleResponse, len(articles))
	for i := range articles {
		result[i] = toArticleResponse(&articles[i], false) // 列表不返回 content
	}
	return result
}

// -------- Service 方法 --------

// GetByID 获取文章详情（预加载所有关联）
func (s *ArticleService) GetByID(ctx context.Context, id uint) (*ArticleResponse, error) {
	// 使用预加载获取文章及所有关联数据
	article, err := s.articleRepo.GetByIDWithAll(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	return toArticleResponse(article, true), nil
}

// List 获取文章列表（支持多种筛选）
func (s *ArticleService) List(ctx context.Context, req *ArticleListRequest) (*repository.PageResult[*ArticleResponse], error) {
	var result *repository.PageResult[model.Article]
	var err error

	// 根据不同条件选择不同的查询方法
	switch {
	case req.TagID != nil:
		// 按标签查询
		result, err = s.articleRepo.GetByTagID(ctx, *req.TagID, req.Page, req.PageSize)

	case req.CategoryID != nil:
		// 按分类查询
		result, err = s.articleRepo.GetByCategoryWithAll(ctx, *req.CategoryID, req.Page, req.PageSize)

	case req.AuthorID != nil:
		// 按作者查询
		result, err = s.articleRepo.GetByAuthorWithAll(ctx, *req.AuthorID, req.Page, req.PageSize)

	case req.Keyword != "":
		// 搜索
		result, err = s.articleRepo.SearchWithAll(ctx, req.Keyword, req.Page, req.PageSize)

	default:
		// 默认：获取所有已发布文章
		result, err = s.articleRepo.GetPublishedWithAll(ctx, req.Page, req.PageSize)
	}

	if err != nil {
		s.logger.Error("failed to list articles", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return &repository.PageResult[*ArticleResponse]{
		List:     toArticleListResponse(result.List),
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// GetByCategory 按分类获取文章
func (s *ArticleService) GetByCategory(ctx context.Context, categoryID uint, page, pageSize int) (*repository.PageResult[*ArticleResponse], error) {
	result, err := s.articleRepo.GetByCategoryWithAll(ctx, categoryID, page, pageSize)
	if err != nil {
		s.logger.Error("failed to get articles by category", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return &repository.PageResult[*ArticleResponse]{
		List:     toArticleListResponse(result.List),
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// GetByTag 按标签获取文章
func (s *ArticleService) GetByTag(ctx context.Context, tagID uint, page, pageSize int) (*repository.PageResult[*ArticleResponse], error) {
	result, err := s.articleRepo.GetByTagID(ctx, tagID, page, pageSize)
	if err != nil {
		s.logger.Error("failed to get articles by tag", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return &repository.PageResult[*ArticleResponse]{
		List:     toArticleListResponse(result.List),
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}, nil
}

// ===== 条件查询 =====

// SearchArticleRequest 文章条件查询请求
type SearchArticleRequest struct {
	Title      string `form:"title" json:"title"`             // 模糊匹配标题
	AuthorID   *uint  `form:"author_id" json:"author_id"`     // 作者ID
	CategoryID *uint  `form:"category_id" json:"category_id"` // 分类ID
	Status     *int8  `form:"status" json:"status"`           // 状态筛选 (0:草稿 1:已发布 2:已归档)
	MinViews   *int   `form:"min_views" json:"min_views"`     // 最低阅读数
	MinLikes   *int   `form:"min_likes" json:"min_likes"`     // 最低点赞数
	StartTime  string `form:"start_time" json:"start_time"`   // 创建时间起始
	EndTime    string `form:"end_time" json:"end_time"`       // 创建时间截止
}

// Search 按条件查询所有文章（不分页）
func (s *ArticleService) Search(ctx context.Context, req *SearchArticleRequest) ([]*ArticleResponse, error) {
	var opts []repository.QueryOption

	// 模糊匹配标题
	if req.Title != "" {
		opts = append(opts, repository.WhereLike("title", req.Title))
	}

	// 作者ID筛选
	if req.AuthorID != nil {
		opts = append(opts, repository.WhereEqual("author_id", *req.AuthorID))
	}

	// 分类ID筛选
	if req.CategoryID != nil {
		opts = append(opts, repository.WhereEqual("category_id", *req.CategoryID))
	}

	// 状态筛选
	if req.Status != nil {
		opts = append(opts, repository.WhereEqual("status", *req.Status))
	}

	// 阅读数筛选
	if req.MinViews != nil {
		opts = append(opts, repository.Where("view_count >= ?", *req.MinViews))
	}

	// 点赞数筛选
	if req.MinLikes != nil {
		opts = append(opts, repository.Where("like_count >= ?", *req.MinLikes))
	}

	// 时间范围
	if req.StartTime != "" {
		opts = append(opts, repository.Where("created_at >= ?", req.StartTime+" 00:00:00"))
	}
	if req.EndTime != "" {
		opts = append(opts, repository.Where("created_at <= ?", req.EndTime+" 23:59:59"))
	}

	// 预加载关联
	opts = append(opts, repository.Preload("Author"))
	opts = append(opts, repository.Preload("Category"))
	opts = append(opts, repository.Preload("Tags"))
	opts = append(opts, repository.OrderBy("created_at", true))

	articles, err := s.articleRepo.GetAll(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to search articles", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toArticleListResponse(articles), nil
}

// GetPublishedArticles 获取所有已发布文章
func (s *ArticleService) GetPublishedArticles(ctx context.Context) ([]*ArticleResponse, error) {
	articles, err := s.articleRepo.GetAll(ctx,
		repository.WhereEqual("status", 1), // 已发布
		repository.Preload("Author"),
		repository.Preload("Category"),
		repository.Preload("Tags"),
		repository.OrderBy("created_at", true),
	)
	if err != nil {
		s.logger.Error("failed to get published articles", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toArticleListResponse(articles), nil
}

// GetAuthorArticles 获取指定作者的所有文章
func (s *ArticleService) GetAuthorArticles(ctx context.Context, authorID uint) ([]*ArticleResponse, error) {
	articles, err := s.articleRepo.GetAll(ctx,
		repository.WhereEqual("author_id", authorID),
		repository.Preload("Author"),
		repository.Preload("Category"),
		repository.Preload("Tags"),
		repository.OrderBy("created_at", true),
	)
	if err != nil {
		s.logger.Error("failed to get author articles", zap.Error(err))
		return nil, apperrors.ErrDatabaseError
	}

	return toArticleListResponse(articles), nil
}
