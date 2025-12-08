package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"my-project/cmd/scripts/commands"
)

var (
	cfgFile string
)

// rootCmd 根命令
var rootCmd = &cobra.Command{
	Use:   "scripts",
	Short: "一次性脚本工具",
	Long:  `用于执行一次性任务的命令行工具，如数据迁移、初始化、清理等。`,
}

func init() {
	// 全局标志
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "configs/config.yaml", "配置文件路径")

	// 注册子命令
	rootCmd.AddCommand(commands.NewMigrateCmd()) // 数据库迁移
	rootCmd.AddCommand(commands.NewSeedCmd())    // 数据填充
	rootCmd.AddCommand(commands.NewCleanupCmd()) // 清理任务
	rootCmd.AddCommand(commands.NewUserCmd())    // 用户相关脚本
	rootCmd.AddCommand(commands.NewCacheCmd())   // 缓存相关脚本
	rootCmd.AddCommand(commands.NewReportCmd())  // 报表生成
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
