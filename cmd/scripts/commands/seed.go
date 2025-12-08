package commands

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/bcrypt"

	"my-project/internal/model"
)

// NewSeedCmd 创建数据填充命令
func NewSeedCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "seed",
		Short: "数据填充",
		Long:  `填充测试数据或初始数据到数据库。`,
	}

	cmd.AddCommand(newSeedAllCmd())
	cmd.AddCommand(newSeedUsersCmd())
	cmd.AddCommand(newSeedProductsCmd())

	return cmd
}

// seed all - 填充所有数据
func newSeedAllCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "all",
		Short: "填充所有测试数据",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			ctx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer ctx.Close()

			fmt.Println("开始填充测试数据...")

			if err := seedUsers(ctx); err != nil {
				return err
			}
			if err := seedProducts(ctx); err != nil {
				return err
			}
			if err := seedCategories(ctx); err != nil {
				return err
			}

			fmt.Println("测试数据填充完成!")
			return nil
		},
	}
}

// seed users - 填充用户数据
func newSeedUsersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "users",
		Short: "填充用户测试数据",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			ctx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer ctx.Close()

			return seedUsers(ctx)
		},
	}
}

// seed products - 填充产品数据
func newSeedProductsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "products",
		Short: "填充产品测试数据",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			ctx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer ctx.Close()

			return seedProducts(ctx)
		},
	}
}

func seedUsers(ctx *BaseContext) error {
	fmt.Println("填充用户数据...")

	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)

	users := []model.User{
		{Username: "admin", Email: "admin@example.com", Password: string(hashedPassword), Nickname: "管理员", Status: 1},
		{Username: "user1", Email: "user1@example.com", Password: string(hashedPassword), Nickname: "用户1", Status: 1},
		{Username: "user2", Email: "user2@example.com", Password: string(hashedPassword), Nickname: "用户2", Status: 1},
	}

	for _, user := range users {
		// 检查是否已存在
		var count int64
		ctx.DB.Model(&model.User{}).Where("username = ?", user.Username).Count(&count)
		if count > 0 {
			fmt.Printf("  - 用户 %s 已存在，跳过\n", user.Username)
			continue
		}

		if err := ctx.DB.Create(&user).Error; err != nil {
			return fmt.Errorf("failed to create user %s: %w", user.Username, err)
		}
		fmt.Printf("  ✓ 创建用户: %s\n", user.Username)
	}

	return nil
}

func seedProducts(ctx *BaseContext) error {
	fmt.Println("填充产品数据...")

	products := []model.Product{
		{Name: "iPhone 15", Description: "Apple iPhone 15 128GB", Price: 5999.00, Stock: 100, Status: 1},
		{Name: "MacBook Pro", Description: "Apple MacBook Pro 14寸 M3", Price: 14999.00, Stock: 50, Status: 1},
		{Name: "AirPods Pro", Description: "Apple AirPods Pro 2代", Price: 1899.00, Stock: 200, Status: 1},
		{Name: "iPad Air", Description: "Apple iPad Air 5代", Price: 4799.00, Stock: 80, Status: 1},
	}

	for _, product := range products {
		var count int64
		ctx.DB.Model(&model.Product{}).Where("name = ?", product.Name).Count(&count)
		if count > 0 {
			fmt.Printf("  - 产品 %s 已存在，跳过\n", product.Name)
			continue
		}

		if err := ctx.DB.Create(&product).Error; err != nil {
			return fmt.Errorf("failed to create product %s: %w", product.Name, err)
		}
		fmt.Printf("  ✓ 创建产品: %s\n", product.Name)
	}

	return nil
}

func seedCategories(baseCtx *BaseContext) error {
	fmt.Println("填充分类数据...")

	categories := []model.Category{
		{Name: "技术", Description: "技术相关文章", Sort: 1},
		{Name: "生活", Description: "生活随笔", Sort: 2},
		{Name: "教程", Description: "教程指南", Sort: 3},
	}

	for _, category := range categories {
		var count int64
		baseCtx.DB.Model(&model.Category{}).Where("name = ?", category.Name).Count(&count)
		if count > 0 {
			fmt.Printf("  - 分类 %s 已存在，跳过\n", category.Name)
			continue
		}

		if err := baseCtx.DB.Create(&category).Error; err != nil {
			return fmt.Errorf("failed to create category %s: %w", category.Name, err)
		}
		fmt.Printf("  ✓ 创建分类: %s\n", category.Name)
	}

	// 填充标签
	tags := []model.Tag{
		{Name: "Go"},
		{Name: "Python"},
		{Name: "JavaScript"},
		{Name: "Docker"},
		{Name: "Kubernetes"},
	}

	for _, tag := range tags {
		var count int64
		baseCtx.DB.Model(&model.Tag{}).Where("name = ?", tag.Name).Count(&count)
		if count > 0 {
			continue
		}

		if err := baseCtx.DB.Create(&tag).Error; err != nil {
			return fmt.Errorf("failed to create tag %s: %w", tag.Name, err)
		}
		fmt.Printf("  ✓ 创建标签: %s\n", tag.Name)
	}

	return nil
}

// 为了消除 unused import 警告
var _ = context.Background
