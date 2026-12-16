package tdx

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/injoyai/ios/v2/client"
	"github.com/injoyai/ios/v2/module/common"
)

// 通讯日志级别保留 tdx 的数值和读写区分，独立于 ios 的日志级别。
const (
	LevelNone  = 0
	LevelDebug = 2
	LevelWrite = 3
	LevelRead  = 4
	LevelInfo  = 5
	LevelError = 7
	LevelAll   = 999
)

// WithLogger 为连接设置日志；nil 使用 slog.Default，不修改应用的全局配置。
func WithLogger(logger *slog.Logger) client.Option {
	return func(c *client.Client) {
		if l, ok := c.Logger.(*connectionLogger); ok {
			l.mu.Lock()
			l.log = logger
			l.mu.Unlock()
		} else {
			c.Logger = newConnectionLogger(logger)
		}
	}
}

// WithDebug 控制通讯日志开关；响应解析错误仍通过连接的 slog.Logger 报告。
func WithDebug(b ...bool) client.Option {
	return client.WithDebug(b...)
}

// WithLevel 设置通讯日志过滤；读写帧还须由 slog Handler 启用 Debug 级别。
func WithLevel(level int) client.Option {
	return func(c *client.Client) {
		if l, ok := c.Logger.(*connectionLogger); ok {
			l.setLevel(level)
			return
		}
		// 外部 ios 日志只有一个读写级别。
		switch {
		case level == LevelAll:
			c.Logger.SetLevel(common.LevelAll)
		case level == LevelNone || level > LevelError:
			c.Logger.SetLevel(common.LevelNone)
		case level <= LevelRead:
			c.Logger.SetLevel(common.LevelDebug)
		case level <= LevelInfo:
			c.Logger.SetLevel(common.LevelInfo)
		default:
			c.Logger.SetLevel(common.LevelError)
		}
	}
}

// connectionLogger 适配 ios 的日志接口，保留通讯过滤与编码设置。
type connectionLogger struct {
	mu     sync.RWMutex
	log    *slog.Logger
	level  int
	debug  bool
	encode func([]byte) string
}

var _ common.Logger = (*connectionLogger)(nil)

func newConnectionLogger(logger *slog.Logger) *connectionLogger {
	return &connectionLogger{log: logger, level: LevelInfo, debug: true, encode: hex.EncodeToString}
}

func (l *connectionLogger) logger() *slog.Logger {
	l.mu.RLock()
	logger := l.log
	l.mu.RUnlock()
	if logger == nil {
		return slog.Default()
	}
	return logger
}

func (cn *conn) logger() *slog.Logger {
	if cn.native != nil {
		if l, ok := cn.native.Logger.(*connectionLogger); ok {
			return l.logger()
		}
	}
	return slog.Default()
}

func (l *connectionLogger) enabled(level int, severity slog.Level) (*slog.Logger, func([]byte) string, bool) {
	l.mu.RLock()
	enabled := l.debug && l.level != LevelNone && (l.level == LevelAll || level >= l.level)
	encode := l.encode
	l.mu.RUnlock()
	logger := l.logger()
	return logger, encode, enabled && logger.Enabled(context.Background(), severity)
}

func (l *connectionLogger) Readln(prefix string, p []byte) {
	if logger, encode, ok := l.enabled(LevelRead, slog.LevelDebug); ok {
		logger.Debug("接收数据", "prefix", prefix, "data", encode(p))
	}
}

func (l *connectionLogger) Writeln(prefix string, p []byte) {
	if logger, encode, ok := l.enabled(LevelWrite, slog.LevelDebug); ok {
		logger.Debug("发送数据", "prefix", prefix, "data", encode(p))
	}
}

func (l *connectionLogger) Infof(format string, v ...interface{}) {
	if logger, _, ok := l.enabled(LevelInfo, slog.LevelInfo); ok {
		logger.Info(strings.TrimRight(fmt.Sprintf(format, v...), "\r\n"))
	}
}

func (l *connectionLogger) Errorf(format string, v ...interface{}) {
	if logger, _, ok := l.enabled(LevelError, slog.LevelError); ok {
		logger.Error(strings.TrimRight(fmt.Sprintf(format, v...), "\r\n"))
	}
}

func (l *connectionLogger) SetEncode(encode func([]byte) string) {
	l.mu.Lock()
	l.encode = encode
	l.mu.Unlock()
}

func (l *connectionLogger) WithUTF8() { l.SetEncode(func(p []byte) string { return string(p) }) }
func (l *connectionLogger) WithHEX()  { l.SetEncode(hex.EncodeToString) }

func (l *connectionLogger) Enable(b ...bool) {
	l.mu.Lock()
	l.debug = len(b) == 0 || b[0]
	l.mu.Unlock()
}

// SetLevel 接收 ios 原生选项 client.WithLevel 传入的级别。
func (l *connectionLogger) SetLevel(level int) {
	switch {
	case level <= common.LevelDebug:
		l.setLevel(LevelDebug)
	case level == common.LevelInfo:
		l.setLevel(LevelInfo)
	case level == common.LevelError:
		l.setLevel(LevelError)
	default:
		l.setLevel(LevelNone)
	}
}

func (l *connectionLogger) setLevel(level int) {
	l.mu.Lock()
	l.level = level
	l.mu.Unlock()
}
