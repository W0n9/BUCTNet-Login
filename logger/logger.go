package logger

import (
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var log *zap.SugaredLogger

// InitLogger 初始化日志配置
func InitLogger(debug bool) {
	var cfg zap.Config
	if debug {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		cfg.EncoderConfig.CallerKey = "caller"
		cfg.EncoderConfig.EncodeCaller = zapcore.FullCallerEncoder
	} else {
		cfg = zap.NewProductionConfig()
		cfg.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
		// 设置时间格式为人类可读的格式 (ISO8601)
		// cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05")
		cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		cfg.EncoderConfig.TimeKey = "time"
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		// 使用控制台编码器替代默认的JSON编码器
		cfg.Encoding = "console"
		cfg.DisableCaller = true
	}

	logger, err := cfg.Build()
	if err != nil {
		panic(err)
	}

	log = logger.Sugar()
}

// GetLogger 获取日志实例
func GetLogger() *zap.SugaredLogger {
	if log == nil {
		InitLogger(false)
	}
	return log
}

// Debug 调试日志
func Debug(args ...any) {
	GetLogger().Debug(args...)
}

// Info 信息日志
func Info(args ...any) {
	GetLogger().Info(args...)
}

// Warn 警告日志
func Warn(args ...any) {
	GetLogger().Warn(args...)
}

// Error 错误日志
func Error(args ...any) {
	GetLogger().Error(args...)
}

// Fatal 致命错误日志
func Fatal(args ...any) {
	GetLogger().Fatal(args...)
}

// Sync 刷新缓冲中的日志，退出前调用
func Sync() {
	_ = GetLogger().Sync()
}

// Debugf 格式化调试日志
func Debugf(template string, args ...any) {
	GetLogger().Debugf(template, args...)
}

// Infof 格式化信息日志
func Infof(template string, args ...any) {
	GetLogger().Infof(template, args...)
}

// Warnf 格式化警告日志
func Warnf(template string, args ...any) {
	GetLogger().Warnf(template, args...)
}

// Errorf 格式化错误日志
func Errorf(template string, args ...any) {
	GetLogger().Errorf(template, args...)
}

// Fatalf 格式化致命错误日志
func Fatalf(template string, args ...any) {
	GetLogger().Fatalf(template, args...)
}

// Debugw 结构化调试日志
func Debugw(msg string, keysAndValues ...any) {
	GetLogger().Debugw(msg, keysAndValues...)
}

// Infow 结构化信息日志
func Infow(msg string, keysAndValues ...any) {
	GetLogger().Infow(msg, keysAndValues...)
}

// Warnw 结构化警告日志
func Warnw(msg string, keysAndValues ...any) {
	GetLogger().Warnw(msg, keysAndValues...)
}

// Errorw 结构化错误日志
func Errorw(msg string, keysAndValues ...any) {
	GetLogger().Errorw(msg, keysAndValues...)
}
