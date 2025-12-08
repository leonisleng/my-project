package commands

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/bcrypt"

	"my-project/internal/model"
)

// NewUserCmd 创建用户相关命令
func NewUserCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "user",
		Short: "用户管理脚本",
		Long:  `用户相关的一次性脚本，如重置密码、批量更新等。`,
	}

	cmd.AddCommand(newUserResetPasswordCmd())
	cmd.AddCommand(newUserDisableCmd())
	cmd.AddCommand(newUserExportCmd())

	return cmd
}

// user reset-password - 重置用户密码
func newUserResetPasswordCmd() *cobra.Command {
	var username string
	var password string

	cmd := &cobra.Command{
		Use:   "reset-password",
		Short: "重置用户密码",
		RunE: func(cmd *cobra.Command, args []string) error {
			if username == "" {
				return fmt.Errorf("username is required")
			}
			if password == "" {
				password = "123456" // 默认密码
			}

			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			// 查找用户
			var user model.User
			if err := baseCtx.DB.WithContext(ctx).Where("username = ?", username).First(&user).Error; err != nil {
				return fmt.Errorf("user not found: %s", username)
			}

			// 加密新密码
			hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("failed to hash password: %w", err)
			}

			// 更新密码
			if err := baseCtx.DB.WithContext(ctx).Model(&user).Update("password", string(hashedPassword)).Error; err != nil {
				return fmt.Errorf("failed to update password: %w", err)
			}

			fmt.Printf("用户 %s 的密码已重置为: %s\n", username, password)
			return nil
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "用户名")
	cmd.Flags().StringVar(&password, "password", "", "新密码 (默认: 123456)")
	cmd.MarkFlagRequired("username")

	return cmd
}

// user disable - 禁用用户
func newUserDisableCmd() *cobra.Command {
	var username string
	var enable bool

	cmd := &cobra.Command{
		Use:   "disable",
		Short: "禁用/启用用户",
		RunE: func(cmd *cobra.Command, args []string) error {
			if username == "" {
				return fmt.Errorf("username is required")
			}

			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			// 查找用户
			var user model.User
			if err := baseCtx.DB.WithContext(ctx).Where("username = ?", username).First(&user).Error; err != nil {
				return fmt.Errorf("user not found: %s", username)
			}

			status := int8(0)
			action := "禁用"
			if enable {
				status = 1
				action = "启用"
			}

			// 更新状态
			if err := baseCtx.DB.WithContext(ctx).Model(&user).Update("status", status).Error; err != nil {
				return fmt.Errorf("failed to update user status: %w", err)
			}

			fmt.Printf("用户 %s 已%s\n", username, action)
			return nil
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "用户名")
	cmd.Flags().BoolVar(&enable, "enable", false, "启用用户 (默认是禁用)")
	cmd.MarkFlagRequired("username")

	return cmd
}

// user export - 导出用户数据
func newUserExportCmd() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "export",
		Short: "导出用户数据",
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, _ := cmd.Flags().GetString("config")
			baseCtx, err := NewBaseContext(configPath)
			if err != nil {
				return err
			}
			defer baseCtx.Close()

			ctx := context.Background()

			var users []model.User
			if err := baseCtx.DB.WithContext(ctx).Find(&users).Error; err != nil {
				return fmt.Errorf("failed to get users: %w", err)
			}

			fmt.Printf("导出 %d 个用户数据到 %s\n", len(users), output)

			// 这里可以实现实际的导出逻辑（CSV、JSON等）
			for _, user := range users {
				fmt.Printf("  - ID: %d, Username: %s, Email: %s, Status: %d\n",
					user.ID, user.Username, user.Email, user.Status)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&output, "output", "users.csv", "输出文件")

	return cmd
}
