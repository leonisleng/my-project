package commands

import (
	"fmt"

	"github.com/spf13/cobra"

	"my-project/internal/model"
)

// NewMigrateCmd 创建数据库迁移命令
func NewMigrateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "数据库迁移",
		Long:  `执行数据库结构迁移，创建或更新表结构。`,
	}

	// 子命令
	cmd.AddCommand(newMigrateUpCmd())
	cmd.AddCommand(newMigrateDownCmd())
	cmd.AddCommand(newMigrateStatusCmd())

	return cmd
}

// migrate up - 执行迁移
func newMigrateUpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "up",
		Short: "执行数据库迁移",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			ctx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer ctx.Close()

			fmt.Println("开始执行数据库迁移...")

			// 自动迁移所有模型
			models := []any{
				&model.User{},
				&model.Product{},
				&model.VersionedProduct{},
				&model.Order{},
				&model.OrderItem{},
				&model.Category{},
				&model.Tag{},
				&model.Article{},
				&model.ArticleTag{},
			}

			for _, m := range models {
				if err := ctx.DB.AutoMigrate(m); err != nil {
					return fmt.Errorf("failed to migrate %T: %w", m, err)
				}
				fmt.Printf("  ✓ 迁移完成: %T\n", m)
			}

			fmt.Println("数据库迁移完成!")
			return nil
		},
	}
}

// migrate down - 回滚迁移 (危险操作)
func newMigrateDownCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "down",
		Short: "回滚数据库迁移（危险操作）",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				fmt.Println("这是一个危险操作，会删除所有表！请使用 --force 确认。")
				return nil
			}

			configPath, _ := cmd.Flags().GetString("config")
			ctx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer ctx.Close()

			fmt.Println("开始回滚数据库...")

			// 删除所有表（按依赖关系倒序）
			tables := []string{
				"article_tags",
				"articles",
				"tags",
				"categories",
				"order_items",
				"orders",
				"versioned_products",
				"products",
				"users",
			}

			for _, table := range tables {
				if err := ctx.DB.Migrator().DropTable(table); err != nil {
					ctx.Logger.Warn(fmt.Sprintf("failed to drop table %s: %v", table, err))
				} else {
					fmt.Printf("  ✓ 删除表: %s\n", table)
				}
			}

			fmt.Println("数据库回滚完成!")
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "确认执行危险操作")
	return cmd
}

// migrate status - 查看迁移状态
func newMigrateStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "查看数据库迁移状态",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			ctx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer ctx.Close()

			fmt.Println("数据库迁移状态:")

			tables := []string{
				"users", "products", "versioned_products",
				"orders", "order_items",
				"categories", "tags", "articles", "article_tags",
			}

			for _, table := range tables {
				exists := ctx.DB.Migrator().HasTable(table)
				status := "✗ 不存在"
				if exists {
					status = "✓ 存在"
				}
				fmt.Printf("  %s: %s\n", table, status)
			}

			return nil
		},
	}
}
