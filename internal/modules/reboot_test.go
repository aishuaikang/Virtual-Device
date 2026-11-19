package modules

import (
	"net"
	"testing"
	"time"
)

const testUDPRebootOfflineSeconds = 1

func startUDPTestServer(t *testing.T, serve func(*net.UDPConn), stop func()) *net.UDPConn {
	t.Helper()
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		serve(listener)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("UDP simulator did not stop")
		}
	})
	return dialUDPTestClient(t, listener.LocalAddr().(*net.UDPAddr))
}

func dialUDPTestClient(t *testing.T, addr *net.UDPAddr) *net.UDPConn {
	t.Helper()
	client, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func writeRebootProbe(t *testing.T, conn net.Conn, command string) {
	t.Helper()
	if _, err := conn.Write([]byte(command)); err != nil {
		t.Fatalf("write %q: %v", command, err)
	}
}

func waitForRebootProbeConnections(t *testing.T, count func() int, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if count() == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("connection count = %d, want %d", count(), want)
}

func assertRebootUDPSilence(t *testing.T, conn *net.UDPConn, isReport func([]byte) bool) {
	t.Helper()
	buf := make([]byte, 2048)
	if err := conn.SetReadDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	// Check any reports that were already in the receive queue before the reboot.
	for {
		n, err := conn.Read(buf)
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			break
		}
		if err != nil || !isReport(buf[:n]) {
			t.Fatalf("unexpected reboot response %q, error %v", buf[:n], err)
		}
	}
	if err := conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	n, err := conn.Read(buf)
	if netErr, ok := err.(net.Error); !ok || !netErr.Timeout() {
		t.Fatalf("expected silence during reboot, received %q, error %v", buf[:n], err)
	}
}
