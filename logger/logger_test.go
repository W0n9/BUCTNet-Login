package logger

import (
	"io"
	"os"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func TestInitLoggerSwitchesLevel(t *testing.T) {
	InitLogger(true)
	if !GetLogger().Desugar().Core().Enabled(zap.DebugLevel) {
		t.Fatal("debug level should be enabled after InitLogger(true)")
	}

	InitLogger(false)
	if GetLogger().Desugar().Core().Enabled(zap.DebugLevel) {
		t.Fatal("debug level should be disabled after InitLogger(false)")
	}
}

// TestFacadeUsesCurrentLogger 证明门面函数在调用时解析当前实例，
// 而不是像包级缓存那样冻结初始化时的 logger。
func TestFacadeUsesCurrentLogger(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStderr := os.Stderr
	os.Stderr = w

	InitLogger(true)
	Debug("debug-visible")

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stderr = oldStderr

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "debug-visible") {
		t.Fatalf("debug log not written to current logger: %q", string(out))
	}
}
