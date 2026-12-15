package simlog

import (
	"bytes"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestConsoleLayout(t *testing.T) {
	var out bytes.Buffer
	logger := newConsole(&out, "", "", false).logger("fpv", "FPV", "device", 2000)
	logger.Info("已连接", "peer", "127.0.0.1:9000")
	want := regexp.MustCompile(`^\d{2}:\d{2}:\d{2}\.\d{3}  INFO   \[FPV\] {11}已连接  device=2000  peer=127\.0\.0\.1:9000\n$`)
	if !want.Match(out.Bytes()) {
		t.Fatalf("unexpected console layout: %q", out.String())
	}
	if column("侦测") != "[侦测]        " || column("定向窄带防御") != "[定向窄带防御]" {
		t.Fatal("module labels no longer line up with ASCII labels")
	}
}

func TestConsoleQuotesAndBoundsFields(t *testing.T) {
	var out bytes.Buffer
	l := newConsole(&out, "DEBUG", "", false).logger("app", "应用")
	l.WithGroup("net").With("name", "two words").Warn("失败\n\xff",
		"err", errors.New("closed\r\nforged\x1b[31m"), slog.Group("detail", "text", strings.Repeat("中", 300)))
	got := out.String()
	if !utf8.ValidString(got) || strings.Count(got, "\n") != 1 || strings.ContainsAny(got, "\r\x1b") ||
		!strings.Contains(got, `"失败\n\xff"`) ||
		!strings.Contains(got, `net.name="two words"  net.err="closed\r\nforged\x1b[31m"  net.detail.text=`) ||
		!strings.HasSuffix(got, strings.Repeat("中", 120)+"…\n") {
		t.Fatalf("unsafe or unbounded fields: %q", got)
	}
}

func TestLevelsAndDebugSelection(t *testing.T) {
	for _, tc := range []struct {
		level, modules string
		want           []string
	}{
		{"", "", []string{"INFO", "WARN", "ERROR"}},
		{" warn ", "", []string{"WARN", "ERROR"}},
		{"ERROR", "fpv", []string{"ERROR"}},
		{"debug", "", []string{"DEBUG", "DEBUG", "INFO", "WARN", "ERROR"}},
		{"DEBUG", " gps, FPV ", []string{"DEBUG", "INFO", "WARN", "ERROR"}},
		{"invalid", "", []string{"WARN", "INFO", "WARN", "ERROR"}},
	} {
		t.Run(tc.level+"-"+tc.modules, func(t *testing.T) {
			var out bytes.Buffer
			c := newConsole(&out, tc.level, tc.modules, false)
			fpv := c.logger("fpv", "FPV")
			other := c.logger("analysis", "解析")
			fpv.Debug("选择")
			other.Debug("其他")
			other.Info("已启动")
			other.Warn("重试")
			other.Error("失败")
			got := regexp.MustCompile(`  (DEBUG|INFO|WARN|ERROR)  `).FindAllStringSubmatch(out.String(), -1)
			if len(got) != len(tc.want) {
				t.Fatalf("want %v, got %s", tc.want, out.String())
			}
			for i, level := range tc.want {
				if got[i][1] != level {
					t.Errorf("want %v, got %s", tc.want, out.String())
				}
			}
			if tc.modules != "" && strings.Contains(out.String(), "其他") {
				t.Error("unexpected debug message from non-selected module")
			}
		})
	}
}

func TestColorIsOptional(t *testing.T) {
	var out bytes.Buffer
	newConsole(&out, "", "", true).logger("app", "应用").Error("失败")
	if !strings.Contains(out.String(), "\x1b[31mERROR\x1b[0m") {
		t.Fatalf("level has no color or missing reset: %q", out.String())
	}
	t.Setenv("NO_COLOR", "1")
	if useColor() {
		t.Error("NO_COLOR ignored")
	}
}
