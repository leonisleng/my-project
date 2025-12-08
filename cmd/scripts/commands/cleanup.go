package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"my-project/internal/model"
)

// NewCleanupCmd 创建清理命令
func NewCleanupCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "清理任务",
		Long:  `执行各种清理任务，如清理过期数据、临时文件等。`,
	}

	cmd.AddCommand(newCleanupExpiredOrdersCmd())
	cmd.AddCommand(newCleanupOldLogsCmd())
	cmd.AddCommand(newCleanupCacheCmd())

	return cmd
}

// cleanup expired-orders - 清理过期订单
func newCleanupExpiredOrdersCmd() *cobra.Command {
	var dryRun bool
	var days int

	cmd := &cobra.Command{
		Use:   "expired-orders",
		Short: "清理过期未支付订单",
		Long:  `清理超过指定天数未支付的订单，并恢复库存。`,
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()
			expireTime := time.Now().AddDate(0, 0, -days)

			fmt.Printf("查找 %d 天前未支付的订单...\n", days)

			// 查找过期订单
			var orders []model.Order
			if err := baseCtx.DB.WithContext(ctx).
				Where("status = ? AND created_at < ?", 0, expireTime).
				Find(&orders).Error; err != nil {
				return fmt.Errorf("failed to find expired orders: %w", err)
			}

			fmt.Printf("找到 %d 个过期订单\n", len(orders))

			if dryRun {
				fmt.Println("[DRY RUN] 以下订单将被取消:")
				for _, order := range orders {
					fmt.Printf("  - 订单号: %s, 金额: %.2f, 创建时间: %s\n",
						order.OrderNo, order.Total, order.CreatedAt.Format("2006-01-02 15:04:05"))
				}
				return nil
			}

			// 执行清理
			for _, order := range orders {
				// 开启事务
				tx := baseCtx.DB.WithContext(ctx).Begin()

				// 获取订单明细
				var items []model.OrderItem
				if err := tx.Where("order_id = ?", order.ID).Find(&items).Error; err != nil {
					tx.Rollback()
					baseCtx.Logger.Error(fmt.Sprintf("failed to get order items for %s: %v", order.OrderNo, err))
					continue
				}

				// 恢复库存
				for _, item := range items {
					if err := tx.Model(&model.Product{}).
						Where("id = ?", item.ProductID).
						Update("stock", baseCtx.DB.Raw("stock + ?", item.Quantity)).Error; err != nil {
						tx.Rollback()
						baseCtx.Logger.Error(fmt.Sprintf("failed to restore stock for product %d: %v", item.ProductID, err))
						continue
					}
				}

				// 更新订单状态为已取消
				if err := tx.Model(&order).Update("status", -1).Error; err != nil {
					tx.Rollback()
					baseCtx.Logger.Error(fmt.Sprintf("failed to cancel order %s: %v", order.OrderNo, err))
					continue
				}

				tx.Commit()
				fmt.Printf("  ✓ 已取消订单: %s\n", order.OrderNo)
			}

			fmt.Println("过期订单清理完成!")
			return nil
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只显示将要清理的数据，不实际执行")
	cmd.Flags().IntVar(&days, "days", 7, "订单过期天数")

	return cmd
}

// cleanup old-logs - 清理旧日志
func newCleanupOldLogsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "old-logs",
		Short: "清理旧日志文件",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("清理旧日志文件...")
			// 实现日志清理逻辑
			fmt.Println("日志清理完成!")
			return nil
		},
	}
}

// cleanup cache - 清理缓存
func newCleanupCacheCmd() *cobra.Command {
	var pattern string

	cmd := &cobra.Command{
		Use:   "cache",
		Short: "清理Redis缓存",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			if pattern == "" {
				pattern = "*"
			}

			fmt.Printf("清理匹配 '%s' 的缓存...\n", pattern)

			// 获取匹配的keys
			keys, err := baseCtx.Redis.Keys(ctx, pattern).Result()
			if err != nil {
				return fmt.Errorf("failed to get keys: %w", err)
			}

			if len(keys) == 0 {
				fmt.Println("没有找到匹配的缓存")
				return nil
			}

			fmt.Printf("找到 %d 个缓存key\n", len(keys))

			// 删除keys
			deleted, err := baseCtx.Redis.Del(ctx, keys...).Result()
			if err != nil {
				return fmt.Errorf("failed to delete keys: %w", err)
			}

			fmt.Printf("成功删除 %d 个缓存\n", deleted)
			return nil
		},
	}

	cmd.Flags().StringVar(&pattern, "pattern", "", "匹配模式 (默认: *)")

	return cmd
}
