// Package simlog formats simulator events independently of Wails and the
// process-wide Go logger. Each running module owns its own traffic counters.
package simlog

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var terminal = newConsole(os.Stderr, os.Getenv("SIM_LOG_LEVEL"), os.Getenv("SIM_LOG_MODULES"), useColor())

type console struct {
	out     *log.Logger
	level   slog.Level
	modules map[string]bool
	color   bool
}

func useColor() bool {
	info, err := os.Stderr.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("TERM") != "dumb" && os.Getenv("NO_COLOR") == ""
}

func newConsole(w io.Writer, level, modules string, color bool) *console {
	c := &console{out: log.New(w, "", 0), color: color, modules: make(map[string]bool)}
	for id := range strings.SplitSeq(strings.ToLower(modules), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.modules[id] = true
		}
	}
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		c.level = slog.LevelDebug
	case "", "info":
		c.level = slog.LevelInfo
	case "warn":
		c.level = slog.LevelWarn
	case "error":
		c.level = slog.LevelError
	default:
		c.logger("app", "应用").Warn("日志级别无效，使用 INFO", "SIM_LOG_LEVEL", level)
	}
	return c
}

func New(id, label string, fields ...any) *Logger {
	return terminal.logger(id, label, fields...)
}

func (c *console) logger(id, label string, fields ...any) *Logger {
	level := c.level
	// Selecting a few modules for debugging must not hide other failures.
	if level < slog.LevelInfo && len(c.modules) > 0 && !c.modules[id] {
		level = slog.LevelInfo
	}
	h := &handler{console: c, level: level, label: column(label)}
	return &Logger{Logger: slog.New(h).With(fields...), debug: level <= slog.LevelDebug}
}

// Labels are the short Chinese or ASCII names used by the desktop app.
func column(label string) string {
	width := 0
	for _, r := range label {
		if r > unicode.MaxASCII {
			width++
		}
		width++
	}
	return "[" + label + "]" + strings.Repeat(" ", max(0, 12-width))
}

type handler struct {
	*console
	level  slog.Level
	label  string
	prefix string
	group  string
}

func (h *handler) Enabled(_ context.Context, level slog.Level) bool { return level >= h.level }

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	var b strings.Builder
	b.WriteString(h.prefix)
	for _, a := range attrs {
		field(&b, h.group, a)
	}
	h.prefix = b.String()
	return &h
}

func (h handler) WithGroup(name string) slog.Handler {
	if name != "" {
		h.group += name + "."
	}
	return &h
}

var colors = map[slog.Level]string{
	slog.LevelDebug: "\x1b[90m", slog.LevelInfo: "\x1b[36m",
	slog.LevelWarn: "\x1b[33m", slog.LevelError: "\x1b[31m",
}

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Time.Format("15:04:05.000  "))
	if h.color {
		b.WriteString(colors[r.Level])
	}
	fmt.Fprintf(&b, "%-5s", r.Level)
	if h.color {
		b.WriteString("\x1b[0m")
	}
	b.WriteString("  " + h.label + "  " + singleLine(r.Message, false) + h.prefix)
	r.Attrs(func(a slog.Attr) bool {
		field(&b, h.group, a)
		return true
	})
	return h.out.Output(0, b.String())
}

func field(b *strings.Builder, group string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		if a.Key != "" {
			group += a.Key + "."
		}
		for _, child := range a.Value.Group() {
			field(b, group, child)
		}
		return
	}
	b.WriteString("  " + singleLine(group+a.Key, true) + "=")
	b.WriteString(singleLine(a.Value.String(), true))
}

// Bound text before quoting. Even a peer-supplied newline or terminal
// escape must stay inside the current record.
func singleLine(value string, field bool) string {
	quote := field && value == ""
	n := 0
	for i, r := range value {
		if n == 120 {
			value = value[:i] + "…"
			break
		}
		if !unicode.IsPrint(r) || r == utf8.RuneError || (field && (unicode.IsSpace(r) || r == '"' || r == '\\')) {
			quote = true
		}
		n++
	}
	if quote {
		return strconv.Quote(value)
	}
	return value
}
