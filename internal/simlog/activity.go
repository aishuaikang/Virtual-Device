package simlog

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"
)

const interval = 30 * time.Second

// Logger is scoped to one module instance. It must not be copied.
type Logger struct {
	*slog.Logger
	debug bool

	mu       sync.Mutex
	timer    *time.Timer
	rx, tx   uint64
	warnings map[issue]uint64
	overflow uint64
	retries  map[string]attempts
}

type issue struct {
	event, peer, reason string
}

type attempts struct {
	count int
	last  time.Time
}

// RX and TX only accept metadata. Neither credentials, coordinates nor raw
// frames can be printed accidentally when turning on debugging.
func (l *Logger) RX(peer, kind string, size int) {
	l.activity(true, peer, kind, size)
}

func (l *Logger) TX(peer, kind string, size int) {
	l.activity(false, peer, kind, size)
}

func (l *Logger) activity(received bool, peer, kind string, size int) {
	if !l.Enabled(context.Background(), slog.LevelInfo) {
		return
	}
	l.mu.Lock()
	l.schedule()
	direction := "TX "
	if received {
		direction = "RX "
		l.rx++
	} else {
		l.tx++
	}
	l.mu.Unlock()
	if l.debug {
		l.Debug(direction+kind, "peer", peer, "bytes", size)
	}
}

// Issue is for recoverable, potentially high-frequency failures. Keep the
// first occurrence and fold identical reports into the next summary. Never
// retain an unbounded list of peer addresses or errors from the network.
func (l *Logger) Issue(event, peer string, err error) {
	if errors.Is(err, net.ErrClosed) || errors.Is(err, context.Canceled) || !l.Enabled(context.Background(), slog.LevelWarn) {
		return
	}
	key := issue{event: event, peer: peer}
	if err != nil {
		key.reason = err.Error()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.schedule()
	if l.warnings == nil {
		l.warnings = make(map[issue]uint64)
	}
	if _, seen := l.warnings[key]; !seen && len(l.warnings) >= 32 {
		l.overflow++
		return
	}
	l.warnings[key]++
	if l.warnings[key] == 1 {
		l.reportIssue(key, 0)
	}
}

func (l *Logger) reportIssue(key issue, repeats uint64) {
	var fields []any
	if key.peer != "" {
		fields = append(fields, "peer", key.peer)
	}
	if key.reason != "" {
		fields = append(fields, "err", key.reason)
	}
	if repeats > 0 {
		fields = append(fields, "repeats", repeats)
	}
	l.Warn(key.event, fields...)
}

// Only configured destinations enter retries, never addresses from clients.
func (l *Logger) DialFailed(peer string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.retries == nil {
		l.retries = make(map[string]attempts)
	}
	state := l.retries[peer]
	state.count++
	now := time.Now()
	if state.count == 1 || now.Sub(state.last) >= interval {
		state.last = now
		var op *net.OpError
		if errors.As(err, &op) {
			err = op.Err // peer is already a separate field.
		}
		l.Warn("连接失败，等待重试", "peer", peer, "failures", state.count, "err", err)
	}
	l.retries[peer] = state
}

func (l *Logger) Connected(peer string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if state, ok := l.retries[peer]; ok {
		delete(l.retries, peer)
		l.Info("连接已恢复", "peer", peer, "failures", state.count)
		return
	}
	l.Info("已连接", "peer", peer)
}

// Start a window only when there is something to report. An idle module
// needs neither a ticker nor a logging goroutine.
func (l *Logger) schedule() {
	if l.timer == nil {
		l.timer = time.AfterFunc(interval, l.Flush)
	}
}

// Flush also runs after the module's last worker exits, so a short session
// never loses its final window and no timer logs after "已停止".
func (l *Logger) Flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	if l.rx != 0 || l.tx != 0 {
		l.Info("收发汇总", "rx", l.rx, "tx", l.tx)
		l.rx, l.tx = 0, 0
	}
	for key, count := range l.warnings {
		if count > 1 {
			l.reportIssue(key, count-1)
		}
	}
	clear(l.warnings)
	if l.overflow > 0 {
		l.Warn("已合并其他告警", "count", l.overflow)
		l.overflow = 0
	}
}
