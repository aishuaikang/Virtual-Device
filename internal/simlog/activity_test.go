package simlog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// The clock advances without establishing a happens-before relationship
// between timer callbacks and earlier reads of the test output.
type recording struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (r *recording) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.Write(p)
}

func (r *recording) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.String()
}

func TestTrafficWindowsAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out recording
		l := newConsole(&out, "", "", false).logger("detection", "侦测", "device", 2000)
		l.RX("client", "请求", 10)
		for range 500 {
			l.TX("client", "数据", 1024)
		}
		time.Sleep(29 * time.Second)
		synctest.Wait()
		if out.String() != "" {
			t.Fatalf("unexpected per-packet output: %s", out.String())
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if !strings.HasSuffix(out.String(), "收发汇总  device=2000  rx=1  tx=500\n") {
			t.Fatalf("first summary: %q", out.String())
		}
		l.TX("client", "数据", 1024)
		l.Flush()
		l.Flush()
		l.Info("已停止")
		time.Sleep(time.Minute)
		synctest.Wait()
		if strings.Count(out.String(), "\n") != 3 || !strings.Contains(out.String(), "rx=0  tx=1\n") ||
			!strings.HasSuffix(out.String(), "已停止  device=2000\n") {
			t.Fatalf("lost, duplicate or late summary: %s", out.String())
		}
	})
}

func TestTrafficVerbosity(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error"} {
		t.Run(level, func(t *testing.T) {
			var out bytes.Buffer
			l := newConsole(&out, level, "", false).logger("fpv", "FPV")
			l.RX("client", "请求", 7)
			l.TX("client", "响应", 42)
			l.Flush()
			got := out.String()
			debug := level == "debug"
			if strings.Contains(got, "RX 请求  peer=client  bytes=7") != debug ||
				strings.Contains(got, "TX 响应  peer=client  bytes=42") != debug ||
				strings.Contains(got, "rx=1  tx=1") != (debug || level == "info") {
				t.Fatalf("unexpected traffic output: %q", got)
			}
		})
	}
}

func TestDialFailuresArePerDestinationAndResetAfterRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		l := newConsole(&out, "info", "", false).logger("analysis", "解析")
		refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
		l.DialFailed("a", refused)
		l.DialFailed("b", refused)
		l.DialFailed("a", refused)
		l.DialFailed("c", context.Canceled)
		if strings.Count(out.String(), "WARN") != 2 {
			t.Fatalf("expected the first failure per destination only: %s", out.String())
		}
		time.Sleep(30 * time.Second)
		l.DialFailed("a", refused)
		l.Connected("a")
		l.DialFailed("a", refused)
		l.Connected("c")
		got := out.String()
		if strings.Count(got, "WARN") != 4 || strings.Count(got, "peer=a  failures=1") != 2 ||
			!strings.Contains(got, `peer=a  failures=3  err="connection refused"`) ||
			!strings.Contains(got, "连接已恢复  peer=a  failures=3") || !strings.Contains(got, "已连接  peer=c") {
			t.Fatalf("incorrect recovery history: %s", got)
		}
	})
}

func TestIssueSuppressionIsBounded(t *testing.T) {
	var out bytes.Buffer
	l := newConsole(&out, "warn", "", false).logger("gps", "GPS")
	l.Issue("关闭", "local", net.ErrClosed)
	l.Issue("关闭", "local", context.Canceled)
	for range 50 {
		l.Issue("发送失败", "a", errors.New("timeout"))
	}
	l.Issue("发送失败", "a", errors.New("reset"))
	if strings.Count(out.String(), "WARN") != 2 || strings.Contains(out.String(), "关闭") {
		t.Fatalf("suppressed a different cause or printed a canceled operation: %s", out.String())
	}
	for i := range 1000 {
		l.Issue("无效命令", fmt.Sprint(i), nil)
	}
	if len(l.warnings) > 32 {
		t.Fatalf("unbounded warning cache: %d", len(l.warnings))
	}
	l.Flush()
	if strings.Count(out.String(), "WARN") != 34 || !strings.Contains(out.String(), "err=timeout  repeats=49") ||
		!strings.Contains(out.String(), "已合并其他告警  count=970") {
		t.Fatalf("incorrect suppressed totals: %s", out.String())
	}
}

func TestConcurrentModulesKeepSeparateCounters(t *testing.T) {
	var out bytes.Buffer
	c := newConsole(&out, "info", "", false)
	a, b := c.logger("gps", "GPS"), c.logger("gps", "GPS")
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 1000 {
				a.RX("a", "命令", 1)
				b.TX("b", "数据", 1)
			}
		})
	}
	wg.Wait()
	a.Flush()
	b.Flush()
	if !strings.Contains(out.String(), "rx=16000  tx=0\n") || !strings.Contains(out.String(), "rx=0  tx=16000\n") ||
		strings.Count(out.String(), "\n") != 2 {
		t.Fatalf("lost or shared counts: %s", out.String())
	}
}
