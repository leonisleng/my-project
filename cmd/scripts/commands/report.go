package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

// NewReportCmd 创建报表命令
func NewReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "报表生成脚本",
		Long:  `生成各种统计报表。`,
	}

	cmd.AddCommand(newReportDailyCmd())
	cmd.AddCommand(newReportOrdersCmd())
	cmd.AddCommand(newReportUsersCmd())

	return cmd
}

// report daily - 日报
func newReportDailyCmd() *cobra.Command {
	var date string

	cmd := &cobra.Command{
		Use:   "daily",
		Short: "生成日报",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			reportDate := time.Now().AddDate(0, 0, -1) // 默认昨天
			if date != "" {
				reportDate, err = time.Parse("2006-01-02", date)
				if err != nil {
					return fmt.Errorf("invalid date format: %w", err)
				}
			}

			startTime := time.Date(reportDate.Year(), reportDate.Month(), reportDate.Day(), 0, 0, 0, 0, time.Local)
			endTime := startTime.AddDate(0, 0, 1)

			fmt.Printf("生成 %s 日报...\n", reportDate.Format("2006-01-02"))
			fmt.Println("========================================")

			// 新增用户数
			var newUsers int64
			baseCtx.DB.WithContext(ctx).Table("users").
				Where("created_at >= ? AND created_at < ?", startTime, endTime).
				Count(&newUsers)
			fmt.Printf("新增用户: %d\n", newUsers)

			// 新增订单数和金额
			var orderCount int64
			var orderTotal float64
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("created_at >= ? AND created_at < ?", startTime, endTime).
				Count(&orderCount)
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("created_at >= ? AND created_at < ?", startTime, endTime).
				Select("COALESCE(SUM(total), 0)").
				Scan(&orderTotal)
			fmt.Printf("新增订单: %d 笔, 金额: %.2f\n", orderCount, orderTotal)

			// 支付订单数和金额
			var paidCount int64
			var paidTotal float64
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("pay_time >= ? AND pay_time < ?", startTime, endTime).
				Count(&paidCount)
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("pay_time >= ? AND pay_time < ?", startTime, endTime).
				Select("COALESCE(SUM(total), 0)").
				Scan(&paidTotal)
			fmt.Printf("支付订单: %d 笔, 金额: %.2f\n", paidCount, paidTotal)

			fmt.Println("========================================")
			fmt.Println("日报生成完成!")

			return nil
		},
	}

	cmd.Flags().StringVar(&date, "date", "", "报表日期 (格式: 2006-01-02，默认昨天)")

	return cmd
}

// report orders - 订单报表
func newReportOrdersCmd() *cobra.Command {
	var startDate string
	var endDate string

	cmd := &cobra.Command{
		Use:   "orders",
		Short: "生成订单报表",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			// 解析日期范围
			start := time.Now().AddDate(0, 0, -30) // 默认最近30天
			end := time.Now()

			if startDate != "" {
				start, _ = time.Parse("2006-01-02", startDate)
			}
			if endDate != "" {
				end, _ = time.Parse("2006-01-02", endDate)
			}

			fmt.Printf("订单报表 (%s ~ %s)\n", start.Format("2006-01-02"), end.Format("2006-01-02"))
			fmt.Println("========================================")

			// 按状态统计
			type StatusCount struct {
				Status int8
				Count  int64
				Total  float64
			}
			var statusCounts []StatusCount
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("created_at >= ? AND created_at <= ?", start, end).
				Select("status, COUNT(*) as count, COALESCE(SUM(total), 0) as total").
				Group("status").
				Scan(&statusCounts)

			statusNames := map[int8]string{
				-1: "已取消",
				0:  "待支付",
				1:  "已支付",
				2:  "已发货",
				3:  "已完成",
			}

			fmt.Println("按状态统计:")
			for _, sc := range statusCounts {
				name := statusNames[sc.Status]
				fmt.Printf("  %s: %d 笔, 金额: %.2f\n", name, sc.Count, sc.Total)
			}

			// 总计
			var totalCount int64
			var totalAmount float64
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("created_at >= ? AND created_at <= ?", start, end).
				Count(&totalCount)
			baseCtx.DB.WithContext(ctx).Table("orders").
				Where("created_at >= ? AND created_at <= ?", start, end).
				Select("COALESCE(SUM(total), 0)").
				Scan(&totalAmount)

			fmt.Println("----------------------------------------")
			fmt.Printf("总计: %d 笔, 金额: %.2f\n", totalCount, totalAmount)
			fmt.Println("========================================")

			return nil
		},
	}

	cmd.Flags().StringVar(&startDate, "start", "", "开始日期 (格式: 2006-01-02)")
	cmd.Flags().StringVar(&endDate, "end", "", "结束日期 (格式: 2006-01-02)")

	return cmd
}

// report users - 用户报表
func newReportUsersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "users",
		Short: "生成用户报表",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			fmt.Println("用户报表")
			fmt.Println("========================================")

			// 总用户数
			var totalUsers int64
			baseCtx.DB.WithContext(ctx).Table("users").Count(&totalUsers)
			fmt.Printf("总用户数: %d\n", totalUsers)

			// 活跃用户数
			var activeUsers int64
			baseCtx.DB.WithContext(ctx).Table("users").Where("status = ?", 1).Count(&activeUsers)
			fmt.Printf("活跃用户: %d\n", activeUsers)

			// 禁用用户数
			var disabledUsers int64
			baseCtx.DB.WithContext(ctx).Table("users").Where("status = ?", 0).Count(&disabledUsers)
			fmt.Printf("禁用用户: %d\n", disabledUsers)

			// 最近7天新增
			weekAgo := time.Now().AddDate(0, 0, -7)
			var weekNewUsers int64
			baseCtx.DB.WithContext(ctx).Table("users").Where("created_at >= ?", weekAgo).Count(&weekNewUsers)
			fmt.Printf("最近7天新增: %d\n", weekNewUsers)

			// 最近30天新增
			monthAgo := time.Now().AddDate(0, 0, -30)
			var monthNewUsers int64
			baseCtx.DB.WithContext(ctx).Table("users").Where("created_at >= ?", monthAgo).Count(&monthNewUsers)
			fmt.Printf("最近30天新增: %d\n", monthNewUsers)

			fmt.Println("========================================")

			return nil
		},
	}
}
