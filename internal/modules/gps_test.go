package modules

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

func gpsReceiver(t *testing.T, source string) (*GPSModule, *net.TCPListener) {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	module := NewGPSModule("127.0.0.1", listener.Addr().(*net.TCPAddr).Port, source,
		config.GPS{Lat: -12.25, Lng: -45.125}, 12.5)
	return module, listener
}

func runGPS(t *testing.T, module *GPSModule) func() {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		module.Start()
	}()
	stop := func() {
		t.Helper()
		module.Stop()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("GPS workers did not exit after Stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func acceptGPS(t *testing.T, listener *net.TCPListener, wait time.Duration) *net.TCPConn {
	t.Helper()
	if err := listener.SetDeadline(time.Now().Add(wait)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readGPSFix(t *testing.T, conn *net.TCPConn, reader *bufio.Reader, timeout time.Duration) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatal(err)
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, "$GNGGA,") ||
		!strings.Contains(line, ",1215.000000,S,04507.500000,W,1,08,0.9,12.500,M,0.0,M,,*") ||
		!strings.HasSuffix(line, "\r\n") {
		t.Fatalf("unexpected GPS fix %q", line)
	}
}

func waitGPSState(t *testing.T, m *GPSModule, connected bool, sent uint64) GPSSnapshot {
	t.Helper()
	deadline := time.Now().Add(750 * time.Millisecond)
	for {
		s := m.Snapshot()
		if s.Connected == connected && s.Sent >= sent {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("connected=%v, sent>=%d not observed, last snapshot %+v", connected, sent, s)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestGPSReportsImmediatelyAndEverySecond(t *testing.T) {
	t.Parallel()
	m, listener := gpsReceiver(t, "")
	start := time.Now()
	stop := runGPS(t, m)
	conn := acceptGPS(t, listener, time.Second)
	reader := bufio.NewReader(conn)
	readGPSFix(t, conn, reader, 750*time.Millisecond)
	first := waitGPSState(t, m, true, 1)
	if first.Sent != 1 || first.LastSentAt < start.UnixMilli() ||
		first.SourceIP != conn.RemoteAddr().(*net.TCPAddr).IP.String() {
		t.Fatalf("unexpected first GPS state %+v", first)
	}
	readGPSFix(t, conn, reader, 2*time.Second)
	second := waitGPSState(t, m, true, 2)
	if dt := second.LastSentAt - first.LastSentAt; dt < 850 || dt > 1750 {
		t.Fatalf("GPS interval was %d ms", dt)
	}
	stop()
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after stopping, got %v", err)
	}
	second.Connected = false
	if got := m.Snapshot(); got != second {
		t.Fatalf("stop did not preserve last fix %+v, got %+v", second, got)
	}
}

func TestGPSRecognizesPeerClosureAndReconnects(t *testing.T) {
	t.Parallel()
	const source = "127.0.0.1"
	m, listener := gpsReceiver(t, source)
	if local, ok := m.dialer.LocalAddr.(*net.TCPAddr); !ok || local.IP.String() != source {
		t.Fatal("explicit source IPv4 was not bound")
	}
	stop := runGPS(t, m)
	first := acceptGPS(t, listener, time.Second)
	readGPSFix(t, first, bufio.NewReader(first), 750*time.Millisecond)
	waitGPSState(t, m, true, 1)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if got := waitGPSState(t, m, false, 1); got.SourceIP != source || got.Sent != 1 {
		t.Fatalf("unexpected disconnected state %+v", got)
	}
	second := acceptGPS(t, listener, clientReconnectInterval+time.Second)
	readGPSFix(t, second, bufio.NewReader(second), 750*time.Millisecond)
	if got := waitGPSState(t, m, true, 2); got.SourceIP != source || got.Sent != 2 {
		t.Fatalf("unexpected reconnected state %+v", got)
	}
	var clients sync.WaitGroup
	for range 8 {
		clients.Go(func() { m.Stop(); _ = m.Snapshot() })
	}
	clients.Wait()
	stop()
}

func TestGPSStopCancelsDialAndIsSafeBeforeStart(t *testing.T) {
	m, _ := gpsReceiver(t, "")
	dialing := make(chan struct{})
	m.dialer.ControlContext = func(ctx context.Context, _, _ string, _ syscall.RawConn) error {
		close(dialing)
		<-ctx.Done()
		return ctx.Err()
	}
	stop := runGPS(t, m)
	select {
	case <-dialing:
	case <-time.After(time.Second):
		t.Fatal("dial never started")
	}
	stop()
	if got := m.Snapshot(); got != (GPSSnapshot{}) {
		t.Fatalf("cancelled dial published a fix %+v", got)
	}
	stopped, _ := gpsReceiver(t, "")
	stopped.Stop()
	runGPS(t, stopped)()
}

func TestGPSShowsRoutedAddressWhenPlatformIsUnavailable(t *testing.T) {
	m, listener := gpsReceiver(t, "")
	defer m.Stop()
	m.rememberSource(&net.OpError{Op: "dial", Net: "tcp4", Addr: listener.Addr(), Err: syscall.ECONNREFUSED})
	if got := m.Snapshot(); got != (GPSSnapshot{SourceIP: "127.0.0.1"}) {
		t.Fatalf("unexpected route hint %+v", got)
	}
}

func TestGPSRejectsInvalidExplicitSource(t *testing.T) {
	for _, source := range []string{"localhost", "::1", "0.0.0.0"} {
		m, _ := gpsReceiver(t, source)
		if m.ctx.Err() == nil {
			m.Stop()
			t.Fatalf("source %q silently fell back to automatic addressing", source)
		}
	}
}

func TestGPSStopInterruptsPartialWrite(t *testing.T) {
	m, _ := gpsReceiver(t, "")
	client, server := net.Pipe()
	defer server.Close()
	m.conn = client
	m.snapshot.Connected = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.sendFixes(m.ctx, client)
	}()
	defer m.Stop()
	// Consume just one byte so the first write stays blocked.
	if err := server.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	m.Stop()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Stop did not unblock the pending GPS write")
	}
	if got := m.Snapshot(); got != (GPSSnapshot{}) {
		t.Fatalf("incomplete write counted as a sent fix %+v", got)
	}
}
