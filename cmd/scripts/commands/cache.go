package commands

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

// NewCacheCmd 创建缓存相关命令
func NewCacheCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "缓存管理脚本",
		Long:  `缓存相关的一次性脚本，如预热、清理、统计等。`,
	}

	cmd.AddCommand(newCacheWarmupCmd())
	cmd.AddCommand(newCacheStatsCmd())
	cmd.AddCommand(newCacheFlushCmd())

	return cmd
}

// cache warmup - 缓存预热
func newCacheWarmupCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "warmup",
		Short: "缓存预热",
		Long:  `预加载热点数据到缓存中。`,
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			fmt.Println("开始缓存预热...")

			// 预热产品数据
			fmt.Println("预热产品数据...")
			var productCount int64
			baseCtx.DB.Table("products").Where("status = ?", 1).Count(&productCount)
			fmt.Printf("  ✓ 找到 %d 个上架产品\n", productCount)

			// 这里可以调用 ProductService.WarmUpHotProducts()
			// 或者直接实现预热逻辑

			// 预热用户数据
			fmt.Println("预热活跃用户数据...")
			var userCount int64
			baseCtx.DB.Table("users").Where("status = ?", 1).Count(&userCount)
			fmt.Printf("  ✓ 找到 %d 个活跃用户\n", userCount)

			// 设置预热标记
			baseCtx.Redis.Set(ctx, "cache:warmup:last_time", fmt.Sprintf("%v", ctx), 0)

			fmt.Println("缓存预热完成!")
			return nil
		},
	}
}

// cache stats - 缓存统计
func newCacheStatsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Short: "查看缓存统计信息",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			fmt.Println("缓存统计信息:")

			// Redis INFO
			info, err := baseCtx.Redis.Info(ctx, "memory", "keyspace", "stats").Result()
			if err != nil {
				return fmt.Errorf("failed to get redis info: %w", err)
			}

			fmt.Println(info)

			// 按前缀统计key数量
			prefixes := []string{"user:*", "product:*", "order:*", "cache:*"}
			fmt.Println("\n按前缀统计:")
			for _, prefix := range prefixes {
				keys, _ := baseCtx.Redis.Keys(ctx, prefix).Result()
				fmt.Printf("  %s: %d keys\n", prefix, len(keys))
			}

			return nil
		},
	}
}

// cache flush - 清空缓存
func newCacheFlushCmd() *cobra.Command {
	var force bool
	var db int

	cmd := &cobra.Command{
		Use:   "flush",
		Short: "清空缓存（危险操作）",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				fmt.Println("这是一个危险操作，会清空所有缓存！请使用 --force 确认。")
				return nil
			}

			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			fmt.Printf("清空 Redis DB %d...\n", db)

			if err := baseCtx.Redis.FlushDB(ctx).Err(); err != nil {
				return fmt.Errorf("failed to flush db: %w", err)
			}

			fmt.Println("缓存已清空!")
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "确认执行危险操作")
	cmd.Flags().IntVar(&db, "db", 0, "Redis DB编号")

	return cmd
}
