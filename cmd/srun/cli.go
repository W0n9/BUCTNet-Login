// srun 校园网客户端：登录、注销、查询、配置与保活。
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/W0n9/BUCTNet-Login/config"
	"github.com/W0n9/BUCTNet-Login/core"
	"github.com/W0n9/BUCTNet-Login/gateway"
	"github.com/W0n9/BUCTNet-Login/keepalive"
	"github.com/W0n9/BUCTNet-Login/logger"
	"github.com/W0n9/BUCTNet-Login/store"
	"github.com/W0n9/BUCTNet-Login/utils"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// Login 登录函数，处理登录流程
func Login(cmd *cobra.Command, args []string) {
	err := LoginE(cmd, args)
	if err != nil {
		logger.Error(err)
	}
}

// LoginE 登录函数，返回错误信息
func LoginE(cmd *cobra.Command, args []string) error {
	account, err := store.ReadAccount()
	if err != nil {
		return err
	}
	logger.Info("尝试登录...")

	portal := core.New(config.GetConfig())
	outcome := portal.Login(account)
	if outcome.Kind != gateway.Online {
		if outcome.Err != nil {
			return outcome.Err
		}
		return fmt.Errorf("登录失败: %s", outcome.Kind)
	}
	logger.Info("登录成功!")

	return store.WriteAccount(account)
}

// Logout 注销函数，处理注销流程
func Logout(cmd *cobra.Command, args []string) {
	err := LogoutE(cmd, args)
	if err != nil {
		logger.Error(err)
	}
}

// LogoutE 注销函数，返回错误信息
func LogoutE(cmd *cobra.Command, args []string) error {
	var err error
	account, err := store.ReadAccount()
	if err != nil {
		return err
	}

	portal := core.New(config.GetConfig())
	_ = portal.Logout(account)

	logger.Info("注销成功!")

	return store.WriteAccount(account)
}

// Info 查询信息函数
func Info(cmd *cobra.Command, args []string) {
	err := InfoE(cmd, args)
	if err != nil {
		logger.Error(err)
	}
}

// InfoE 查询信息函数，返回错误信息
func InfoE(cmd *cobra.Command, args []string) error {
	portal := core.New(config.GetConfig())
	outcome := portal.Info()
	if outcome.Kind != gateway.Online {
		if outcome.Err != nil {
			return outcome.Err
		}
		return fmt.Errorf("查询失败: %s", outcome.Kind)
	}
	if outcome.Info == nil {
		return fmt.Errorf("网关未返回用户信息")
	}
	fmt.Println(outcome.Info.String())
	return nil
}

// Config 配置账号密码函数
func Config(cmd *cobra.Command, args []string) {
	err := ConfigE(cmd, args)
	if err != nil {
		logger.Error(err)
	}
}

// ConfigE 配置账号密码函数，返回错误信息
func ConfigE(cmd *cobra.Command, args []string) error {

	in := os.Stdin
	fmt.Print("设置校园网账号:\n>")
	username := readInput(in)

	// 使用终端静默读密码（不回显）
	fmt.Print("设置校园网密码(隐私输入):\n>")
	fd := int(os.Stdin.Fd())
	bytePwd, err := term.ReadPassword(fd)
	if err != nil {
		return err
	}
	fmt.Println()
	pwd := string(bytePwd)

	username = strings.TrimSpace(username)
	pwd = strings.TrimSpace(pwd)

	if err := store.SetAccount(username, pwd); err != nil {
		return err
	}
	logger.Info("账号密码已被保存")
	return nil
}

// Keepalive 保持在线功能，定期检查网络状态并自动重连
func Keepalive(cmd *cobra.Command, args []string) {
	err := KeepaliveE(cmd, args)
	if err != nil {
		logger.Error(err)
	}
}

// KeepaliveE 保持在线功能，返回错误信息
func KeepaliveE(cmd *cobra.Command, args []string) error {
	interval, err := cmd.Flags().GetInt("interval")
	if err != nil {
		interval = 30 // 默认30秒检查一次
	}

	account, err := store.ReadAccount()
	if err != nil {
		return err
	}

	// 检查间隔（正常状态）；连续失败时由 keepalive supervisor 退避
	baseInterval := time.Duration(interval) * time.Second
	if baseInterval <= 0 {
		baseInterval = 30 * time.Second
	}

	// 尝试获取单实例锁
	lockMgr, err := utils.NewLockManager()
	if err != nil {
		return err
	}
	if err := lockMgr.TryLock(os.Getpid()); err != nil {
		return err
	}
	// 确保退出时释放锁
	defer lockMgr.Unlock()

	logger.Info("启动保持在线功能...")
	logger.Info(fmt.Sprintf("检查间隔: %s（连续失败时最长 %s）", baseInterval, keepalive.RetryLimit(baseInterval)))
	logger.Info(fmt.Sprintf("账号: %s", account.Username))
	logger.Info("按 Ctrl+C 退出")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 锁心跳独立于探测周期，避免退避期间锁时间戳过期被其他实例抢占
	var wg sync.WaitGroup
	wg.Go(func() {
		heartbeatLock(ctx, lockMgr)
	})

	portal := core.New(config.GetConfig())
	sup := keepalive.New(baseInterval,
		func() gateway.Outcome { return portal.Info() },
		func() gateway.Outcome { return portal.Login(account) },
	)
	sup.Run(ctx)
	wg.Wait()

	logger.Info("正在退出保持在线功能...")
	return nil
}

// heartbeatLock 定期刷新锁时间戳，直到 ctx 取消。
func heartbeatLock(ctx context.Context, lockMgr *utils.LockManager) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := lockMgr.UpdateLockTimestamp(); err != nil {
				logger.Debugf("更新锁时间戳失败: %s", err)
			}
		}
	}
}

// readInput 读取输入内容
func readInput(in io.Reader) string {
	reader := bufio.NewReader(in)
	line, _, err := reader.ReadLine()
	if err != nil {
		panic(err)
	}
	return string(line)
}

// VersionString 返回版本信息字符串
func VersionString() string {
	return fmt.Sprintln("System:") +
		fmt.Sprintf("\tOS:%s ARCH:%s GO:%s\n", runtime.GOOS, runtime.GOARCH, runtime.Version()) +
		fmt.Sprintln("About:") +
		fmt.Sprintf("\tVersion: %s\n", Version)
}
