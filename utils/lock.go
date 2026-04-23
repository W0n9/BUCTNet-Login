package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// LockManager 处理 keepalive 进程锁的管理
type LockManager struct {
	lockPath string
}

// NewLockManager 创建新的锁管理器
func NewLockManager() *LockManager {
	homeDir, _ := os.UserHomeDir()
	lockDir := filepath.Join(homeDir, ".BUCTNet-Login")
	return &LockManager{
		lockPath: filepath.Join(lockDir, "keepalive.lock"),
	}
}

// TryLock 尝试获取锁，如果成功返回 nil，否则返回错误信息
// 如果检测到旧进程已死亡，会自动清理并允许新进程继续
func (lm *LockManager) TryLock(currentPID int) error {
	// 确保目录存在
	lockDir := filepath.Dir(lm.lockPath)
	if err := os.MkdirAll(lockDir, 0755); err != nil {
		return fmt.Errorf("创建锁目录失败: %v", err)
	}

	// 检查是否已存在锁文件
	if oldPID, err := lm.readLock(); err == nil {
		// 锁文件存在，检查该 PID 对应的进程是否仍活跃
		if lm.isProcessAlive(oldPID) {
			return fmt.Errorf("另一个 keepalive 实例正在运行 (PID: %d)，请先停止或确认进程", oldPID)
		}
		// 进程已死亡，清理旧锁
		_ = os.Remove(lm.lockPath)
	}

	// 创建新的锁文件（原子写入）
	pidStr := strconv.Itoa(currentPID)
	if err := os.WriteFile(lm.lockPath, []byte(pidStr), 0644); err != nil {
		return fmt.Errorf("创建锁文件失败: %v", err)
	}

	return nil
}

// Unlock 删除锁文件，允许其他实例启动
func (lm *LockManager) Unlock() error {
	if err := os.Remove(lm.lockPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除锁文件失败: %v", err)
	}
	return nil
}

// readLock 读取锁文件中的 PID
func (lm *LockManager) readLock() (int, error) {
	data, err := os.ReadFile(lm.lockPath)
	if err != nil {
		return 0, err
	}

	pidStr := strings.TrimSpace(string(data))
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		return 0, fmt.Errorf("锁文件内容无效: %s", pidStr)
	}

	return pid, nil
}

// isProcessAlive 检查指定 PID 的进程是否仍活跃
func (lm *LockManager) isProcessAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer proc.Release()

	// 在 Unix 系统上发送信号 0 来检查进程是否存在
	// 在 Windows 上 FindProcess 只检查句柄有效性
	err = proc.Signal(os.Signal(nil))
	return err == nil
}
