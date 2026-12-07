// srun 校园网客户端：登录、注销、查询、配置与保活。
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/W0n9/BUCTNet-Login/core"
	"github.com/W0n9/BUCTNet-Login/gateway"
	"github.com/W0n9/BUCTNet-Login/logger"
	"github.com/W0n9/BUCTNet-Login/model"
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

	outcome := core.Login(account)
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

	_ = core.Logout(account)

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
	outcome := core.Info()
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

	// 检查间隔（正常状态）；连续失败时按 retryDelay 退避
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
	logger.Info(fmt.Sprintf("检查间隔: %s（连续失败时最长 %s）", baseInterval, retryLimit(baseInterval)))
	logger.Info(fmt.Sprintf("账号: %s", account.Username))
	logger.Info("按 Ctrl+C 退出")

	// 设置信号处理
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// 启动时先尝试登录一次
	failures := 0
	delay := baseInterval
	if err := ensureOnline(account); err != nil {
		failures = 1
		delay = retryDelay(baseInterval, failures)
		logger.Infof("初始登录尝试失败: %s（%s 后重试）", err, delay)
	}

	// 锁心跳独立于检查间隔，避免退避期间锁时间戳过期被其他实例抢占
	lockTicker := time.NewTicker(10 * time.Second)
	defer lockTicker.Stop()

	checkTimer := time.NewTimer(delay)
	defer checkTimer.Stop()

	// 主循环
	for {
		select {
		case <-checkTimer.C:
			if err := ensureOnline(account); err != nil {
				failures++
				delay = retryDelay(baseInterval, failures)
				logger.Debugf("保持在线出错: %s（第 %d 次失败，%s 后重试）", err, failures, delay)
			} else {
				failures = 0
				delay = baseInterval
			}
			checkTimer.Reset(delay)
		case <-lockTicker.C:
			// 更新锁时间戳，表示进程仍在运行
			if err := lockMgr.UpdateLockTimestamp(); err != nil {
				logger.Debug(fmt.Sprintf("更新锁时间戳失败: %s", err.Error()))
			}
		case <-sigChan:
			// 收到退出信号
			logger.Info("正在退出保持在线功能...")
			return nil
		}
	}
}

// 保活重试的退避边界：失败时逐次加倍，且不会把正常检查间隔缩短
const (
	minRetryInterval = 5 * time.Second
	maxRetryInterval = 15 * time.Second
)

// retryLimit 返回有效退避上限；正常检查间隔本身更长时以正常间隔为准。
func retryLimit(base time.Duration) time.Duration {
	if base > maxRetryInterval {
		return base
	}
	return maxRetryInterval
}

// retryDelay 返回连续失败 failures 次后的下一次检查间隔。
func retryDelay(base time.Duration, failures int) time.Duration {
	if base < minRetryInterval {
		base = minRetryInterval
	}
	if failures < 1 {
		failures = 1
	}
	limit := retryLimit(base)
	d := base
	for i := 1; i < failures; i++ {
		d *= 2
		if d >= limit {
			return limit
		}
	}
	return d
}

// ensureOnline 查询在线状态，并且只在「离线需登录」时尝试重新登录。
func ensureOnline(account *model.Account) error {
	outcome := core.Info()
	switch outcome.Kind {
	case gateway.Online:
		logger.Debug("网络在线，无需重连")
		return nil
	case gateway.GatewayUnavailable:
		// 网关 5xx 或网络层错误：重新登录同样会失败，直接退避等待恢复
		if outcome.Err != nil {
			logger.Warnf("网关暂时不可用，跳过重登，等待恢复: %s", outcome.Err)
			return outcome.Err
		}
		return fmt.Errorf("网关暂时不可用")
	case gateway.Rejected:
		// 网关明确拒绝：不自动重登，保留原始原因
		if outcome.Err != nil {
			logger.Warnf("网关拒绝查询: %s", outcome.Err)
			return outcome.Err
		}
		return fmt.Errorf("网关拒绝查询: %s", outcome.Reason)
	case gateway.OfflineNeedsLogin:
		logger.Info("检测到网络离线，尝试重新登录...")
		result := core.Login(account)
		if result.Kind == gateway.Online {
			logger.Info("重新登录成功")
			return nil
		}
		if result.Err != nil {
			logger.Warnf("重新登录失败: %s", result.Err)
			return result.Err
		}
		return fmt.Errorf("重新登录失败: %s", result.Kind)
	default:
		return fmt.Errorf("未知网关结局: %s", outcome.Kind)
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
