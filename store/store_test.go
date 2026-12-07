package store

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/W0n9/BUCTNet-Login/logger"
)

// TestReadAccountUsesCurrentLogger 证明非 cmd 包在调用时才解析 logger，
// --debug 初始化后能看到 store 的 Debugf 输出。
func TestReadAccountUsesCurrentLogger(t *testing.T) {
	oldRoot := RootPath
	RootPath = t.TempDir()
	defer func() { RootPath = oldRoot }()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStderr := os.Stderr
	os.Stderr = w

	logger.InitLogger(true)
	_, _ = ReadAccount()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stderr = oldStderr

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "打开账号文件错误") {
		t.Fatalf("expected Debugf output from ReadAccount, got %q", string(out))
	}
}
