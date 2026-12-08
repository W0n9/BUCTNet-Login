package store

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/W0n9/BUCTNet-Login/logger"
	"github.com/W0n9/BUCTNet-Login/model"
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

// TestReadAccountFallsBackToLegacyPath 证明旧版本写在 ~/.srun 的账号仍可读取，
// 用户升级后不需要重新执行 config。
func TestReadAccountFallsBackToLegacyPath(t *testing.T) {
	oldRoot := RootPath
	RootPath = t.TempDir()
	defer func() { RootPath = oldRoot }()

	legacyDir := filepath.Join(RootPath, legacyAccountDirName)
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatal(err)
	}
	legacyJSON := []byte(`{"username":"legacy-user","password":"legacy-pass"}`)
	encoded := base64.RawStdEncoding.EncodeToString(legacyJSON)
	if err := os.WriteFile(filepath.Join(legacyDir, accountFileName), []byte(encoded), 0600); err != nil {
		t.Fatal(err)
	}

	account, err := ReadAccount()
	if err != nil {
		t.Fatalf("ReadAccount: %v", err)
	}
	if account.Username != "legacy-user" || account.Password != "legacy-pass" {
		t.Fatalf("unexpected account: %+v", account)
	}
}

// TestWriteAccountUsesCanonicalPath 证明新写入落在 ~/.BUCTNet-Login，而不是旧目录。
func TestWriteAccountUsesCanonicalPath(t *testing.T) {
	oldRoot := RootPath
	RootPath = t.TempDir()
	defer func() { RootPath = oldRoot }()

	if err := WriteAccount(&model.Account{Username: "new-user", Password: "new-pass"}); err != nil {
		t.Fatalf("WriteAccount: %v", err)
	}

	canonical := filepath.Join(RootPath, accountDirName, accountFileName)
	if _, err := os.Stat(canonical); err != nil {
		t.Fatalf("expected account file at %s: %v", canonical, err)
	}
	if _, err := os.Stat(filepath.Join(RootPath, legacyAccountDirName, accountFileName)); !os.IsNotExist(err) {
		t.Fatalf("legacy account file should not be created, stat err = %v", err)
	}
}
