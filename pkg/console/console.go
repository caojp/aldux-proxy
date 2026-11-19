// Package console 基于 logrus 提供带高亮标签的控制台日志。
//
// Node 与 Manager 共用同一套渲染规则：时间戳 + 高亮级别标签 + 模块标签 + 消息，
// 例如：
//
//	2026-11-19 21:51:12.345  INFO  [NodeServer    ] Node registered successfully
//
// 结构化字段以 key=value 形式追加在消息之后。
// 颜色只在标准输出连接到终端时启用；重定向到文件、systemd journal 等场景
// 自动降级为纯文本，避免日志中混入转义字符。
package console

import (
	"bytes"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// 控制台渲染参数。
const (
	levelWidth  = 5  // DEBUG/INFO/WARN/ERROR/FATAL 的最长长度为 5
	moduleWidth = 14 // 模块标签补齐宽度，保证消息列对齐

	ansiReset = "\x1b[0m"
	ansiBold  = "\x1b[1m"
	ansiGray  = "\x1b[90m"
	ansiCyan  = "\x1b[36m"

	traceStyle = "\x1b[100;37m" // 亮黑底 + 白字
	debugStyle = "\x1b[100;97m" // 亮黑底 + 亮白字
	infoStyle  = "\x1b[42;30m"  // 绿底 + 黑字
	warnStyle  = "\x1b[43;30m"  // 黄底 + 黑字
	errorStyle = "\x1b[41;97m"  // 红底 + 亮白字
	fatalStyle = "\x1b[45;97m"  // 洋红底 + 亮白字
)

// base 是所有模块日志器共享的底层 logrus 实例。
var base = newBaseLogger()

// colorEnabled 决定是否输出 ANSI 颜色。
var colorEnabled = detectColor()

// Logger 是绑定了模块标签的日志器。
type Logger struct {
	entry *logrus.Entry
}

// New 创建绑定模块标签的日志器。
func New(module string) *Logger {
	return &Logger{entry: base.WithField("module", module)}
}

// With 附加结构化字段，支持 key/value 成对传参。
func (l *Logger) With(kv ...any) *Logger {
	if len(kv) == 0 {
		return l
	}
	return &Logger{entry: l.entry.WithFields(toFields(kv))}
}

// Debug 输出 DEBUG 级别日志。
func (l *Logger) Debug(message string, kv ...any) { l.write(logrus.DebugLevel, message, kv) }

// Info 输出 INFO 级别日志。
func (l *Logger) Info(message string, kv ...any) { l.write(logrus.InfoLevel, message, kv) }

// Warn 输出 WARN 级别日志。
func (l *Logger) Warn(message string, kv ...any) { l.write(logrus.WarnLevel, message, kv) }

// Error 输出 ERROR 级别日志。
func (l *Logger) Error(message string, kv ...any) { l.write(logrus.ErrorLevel, message, kv) }

// Fatal 输出 FATAL 级别日志。
func (l *Logger) Fatal(message string, kv ...any) { l.write(logrus.FatalLevel, message, kv) }

// Log 按字符串级别输出日志，供节点日志管理器复用。
func (l *Logger) Log(level, message string, kv ...any) {
	l.write(ParseLevel(level), message, kv)
}

// write 合并字段后交给 logrus 输出。
func (l *Logger) write(level logrus.Level, message string, kv []any) {
	entry := l.entry
	if len(kv) > 0 {
		entry = entry.WithFields(toFields(kv))
	}
	entry.Log(level, message)
}

// ParseLevel 把日志级别字符串映射为 logrus 级别。
func ParseLevel(level string) logrus.Level {
	switch strings.ToUpper(level) {
	case "TRACE":
		return logrus.TraceLevel
	case "DEBUG":
		return logrus.DebugLevel
	case "WARN", "WARNING":
		return logrus.WarnLevel
	case "ERROR":
		return logrus.ErrorLevel
	case "FATAL":
		return logrus.FatalLevel
	case "PANIC":
		return logrus.PanicLevel
	default:
		return logrus.InfoLevel
	}
}

// newBaseLogger 构造共享的 logrus 实例。
func newBaseLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(os.Stdout)
	l.SetFormatter(&formatter{})
	l.SetLevel(logrus.DebugLevel)
	return l
}

// toFields 把 key/value 参数转换为 logrus.Fields。
func toFields(kv []any) logrus.Fields {
	fields := make(logrus.Fields, (len(kv)+1)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			key = "field"
		}
		fields[key] = kv[i+1]
	}
	return fields
}

// formatter 把 logrus 日志渲染为单行彩色文本。
type formatter struct{}

// Format 实现 logrus.Formatter。
func (f *formatter) Format(entry *logrus.Entry) ([]byte, error) {
	var b bytes.Buffer

	ts := entry.Time
	if ts.IsZero() {
		ts = time.Now()
	}
	label := levelLabel(entry.Level)
	module, _ := entry.Data["module"].(string)

	if colorEnabled {
		b.WriteString(ansiGray)
		b.WriteString(ts.Format("2006-01-02 15:04:05.000"))
		b.WriteString(ansiReset)
		b.WriteByte(' ')
		b.WriteString(levelStyle(entry.Level))
		b.WriteString(ansiBold)
		b.WriteString(padRight(label, levelWidth))
		b.WriteString(ansiReset)
		if module != "" {
			b.WriteByte(' ')
			b.WriteString(ansiCyan)
			b.WriteByte('[')
			b.WriteString(padRight(module, moduleWidth))
			b.WriteByte(']')
			b.WriteString(ansiReset)
		}
	} else {
		b.WriteString(ts.Format("2006-01-02 15:04:05.000"))
		b.WriteByte(' ')
		b.WriteString(padRight(label, levelWidth))
		if module != "" {
			b.WriteString(" [")
			b.WriteString(module)
			b.WriteByte(']')
		}
	}
	b.WriteByte(' ')
	b.WriteString(entry.Message)

	keys := make([]string, 0, len(entry.Data))
	for key := range entry.Data {
		if key == "module" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		b.WriteByte(' ')
		b.WriteString(key)
		b.WriteByte('=')
		appendValue(&b, entry.Data[key])
	}
	b.WriteByte('\n')

	return b.Bytes(), nil
}

// levelLabel 把 logrus 级别映射为渲染用标签。
func levelLabel(level logrus.Level) string {
	switch level {
	case logrus.PanicLevel, logrus.FatalLevel:
		return "FATAL"
	case logrus.ErrorLevel:
		return "ERROR"
	case logrus.WarnLevel:
		return "WARN"
	case logrus.InfoLevel:
		return "INFO"
	case logrus.DebugLevel:
		return "DEBUG"
	default:
		return "TRACE"
	}
}

// levelStyle 返回级别标签的高亮样式。
func levelStyle(level logrus.Level) string {
	switch level {
	case logrus.PanicLevel, logrus.FatalLevel:
		return fatalStyle
	case logrus.ErrorLevel:
		return errorStyle
	case logrus.WarnLevel:
		return warnStyle
	case logrus.InfoLevel:
		return infoStyle
	case logrus.DebugLevel:
		return debugStyle
	default:
		return traceStyle
	}
}

// detectColor 判断是否应输出 ANSI 颜色。
// NO_COLOR 优先关闭；ALDUX_LOG_COLOR=1 可强制开启（用于支持颜色的管道/CI）。
func detectColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if v := strings.ToLower(os.Getenv("ALDUX_LOG_COLOR")); v == "1" || v == "true" {
		// 强制开启：终端场景下补开 Windows VT，管道/CI 场景直接输出转义序列
		if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			enableVirtualTerminal()
		}
		return true
	}
	fi, err := os.Stdout.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	return enableVirtualTerminal()
}

// padRight 用空格把字符串补齐到指定宽度。
func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	var b strings.Builder
	b.WriteString(s)
	for i := len(s); i < width; i++ {
		b.WriteByte(' ')
	}
	return b.String()
}

// appendValue 渲染结构化字段值，覆盖日志中常见的类型。
func appendValue(b *bytes.Buffer, value any) {
	switch v := value.(type) {
	case nil:
		b.WriteString("<nil>")
	case error:
		b.WriteString(v.Error())
	case string:
		b.WriteString(v)
	case []byte:
		b.WriteByte('[')
		for i, c := range v {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strconv.Itoa(int(c)))
		}
		b.WriteByte(']')
	case time.Duration:
		b.WriteString(v.String())
	case time.Time:
		b.WriteString(v.Format("2006-01-02 15:04:05.000"))
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case int:
		b.WriteString(strconv.Itoa(v))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case uint64:
		b.WriteString(strconv.FormatUint(v, 10))
	case float64:
		b.WriteString(strconv.FormatFloat(v, 'g', -1, 64))
	case interface{ String() string }:
		b.WriteString(v.String())
	default:
		b.WriteString(reflect.TypeOf(v).String())
	}
}
