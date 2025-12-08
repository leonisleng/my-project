package model

// Category 文章分类
type Category struct {
	BaseModel
	Name        string `gorm:"size:50;not null" json:"name"`
	Description string `gorm:"size:200" json:"description"`
	Sort        int    `gorm:"default:0" json:"sort"`
}

func (Category) TableName() string {
	return "categories"
}

// Tag 标签
type Tag struct {
	BaseModel
	Name string `gorm:"size:50;uniqueIndex;not null" json:"name"`
}

func (Tag) TableName() string {
	return "tags"
}

// Article 文章
type Article struct {
	BaseModel
	Title      string `gorm:"size:200;not null" json:"title"`
	Content    string `gorm:"type:text" json:"content"`
	Summary    string `gorm:"size:500" json:"summary"`
	Cover      string `gorm:"size:255" json:"cover"`
	AuthorID   uint   `gorm:"index;not null" json:"author_id"`
	CategoryID uint   `gorm:"index;not null" json:"category_id"`
	ViewCount  int    `gorm:"default:0" json:"view_count"`
	LikeCount  int    `gorm:"default:0" json:"like_count"`
	Status     int8   `gorm:"default:0" json:"status"` // 0: draft, 1: published, 2: archived

	// 预加载关联（不创建外键约束，只用于 GORM 预加载）
	Author   *User     `gorm:"foreignKey:AuthorID;references:ID;constraint:false" json:"author,omitempty"`
	Category *Category `gorm:"foreignKey:CategoryID;references:ID;constraint:false" json:"category,omitempty"`
	Tags     []Tag     `gorm:"many2many:article_tags;constraint:false" json:"tags,omitempty"`
}

func (Article) TableName() string {
	return "articles"
}

// ArticleTag 文章标签关联表（多对多）
type ArticleTag struct {
	ArticleID uint `gorm:"primaryKey" json:"article_id"`
	TagID     uint `gorm:"primaryKey" json:"tag_id"`
}

func (ArticleTag) TableName() string {
	return "article_tags"
}
