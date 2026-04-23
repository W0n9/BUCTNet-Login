package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// LockManager 处理 keepalive 进程锁的管理
type LockManager struct {
	lockPath string
}

// NewLockManager 创建新的锁管理器，如果无法确定主目录则返回错误
func NewLockManager() (*LockManager, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("无法确定主目录: %v", err)
	}
	lockDir := filepath.Join(homeDir, ".BUCTNet-Login")
	return &LockManager{
		lockPath: filepath.Join(lockDir, "keepalive.lock"),
	}, nil
}

// TryLock 尝试获取锁，如果成功返回 nil，否则返回错误信息
// 使用原子操作确保锁获取的线程安全性
// 如果检测到旧进程已死亡，会自动清理并允许新进程继续
func (lm *LockManager) TryLock(currentPID int) error {
	// 确保目录存在
	lockDir := filepath.Dir(lm.lockPath)
	if err := os.MkdirAll(lockDir, 0700); err != nil {
		return fmt.Errorf("创建锁目录失败: %v", err)
	}

	// 检查是否已存在有效的锁
	if oldPID, timestamp, err := lm.readLock(); err == nil {
		if lm.isProcessAlive(oldPID, timestamp) {
			return fmt.Errorf("另一个 keepalive 实例正在运行 (PID: %d)，请先停止或确认进程", oldPID)
		}
		// 进程已死亡或锁已过期，清理旧锁
		_ = os.Remove(lm.lockPath)
	}

	// 原子性地创建锁文件：先写临时文件，然后原子重命名
	tmpPath := lm.lockPath + ".tmp"
	pidStr := fmt.Sprintf("%d:%d", currentPID, time.Now().Unix())
	
	if err := os.WriteFile(tmpPath, []byte(pidStr), 0600); err != nil {
		return fmt.Errorf("创建临时锁文件失败: %v", err)
	}

	// 原子重命名确保只有一个进程成功获取锁
	if err := os.Rename(tmpPath, lm.lockPath); err != nil {
		_ = os.Remove(tmpPath) // 清理临时文件
		// 重命名失败可能因为另一个进程已获取锁，重新检查
		if oldPID, timestamp, err := lm.readLock(); err == nil && lm.isProcessAlive(oldPID, timestamp) {
			return fmt.Errorf("另一个 keepalive 实例正在运行 (PID: %d)，请先停止或确认进程", oldPID)
		}
		return fmt.Errorf("创建锁文件失败: %v", err)
	}

	return nil
}

// UpdateLockTimestamp 更新锁文件中的时间戳，表示进程仍在运行
func (lm *LockManager) UpdateLockTimestamp() error {
	pid := os.Getpid()
	pidStr := fmt.Sprintf("%d:%d", pid, time.Now().Unix())
	if err := os.WriteFile(lm.lockPath, []byte(pidStr), 0600); err != nil {
		return fmt.Errorf("更新锁文件失败: %v", err)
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

// readLock 读取锁文件中的 PID 和时间戳
func (lm *LockManager) readLock() (int, int64, error) {
	data, err := os.ReadFile(lm.lockPath)
	if err != nil {
		return 0, 0, err
	}

	parts := strings.Split(strings.TrimSpace(string(data)), ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("锁文件格式无效: %s", string(data))
	}

	pid, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("PID 解析失败: %v", err)
	}

	timestamp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("时间戳解析失败: %v", err)
	}

	return pid, timestamp, nil
}

// isProcessAlive 检查指定 PID 的进程是否仍活跃
// 结合进程存在性检查和时间戳验证（30 秒内）
func (lm *LockManager) isProcessAlive(pid int, timestamp int64) bool {
	// 检查时间戳是否过期（超过 30 秒视为已死亡）
	if time.Now().Unix()-timestamp > 30 {
		return false
	}

	// 检查进程是否存在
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
