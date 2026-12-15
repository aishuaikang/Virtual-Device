package modules

import (
	"net"
	"testing"
	"time"
)

const testUDPRebootOfflineSeconds = 1

func startUDPTestServer(t *testing.T, module preparedModule, listener *udpListener, run func()) *net.UDPConn {
	t.Helper()
	if err := module.Prepare(); err != nil {
		t.Fatalf("prepare UDP module: %v", err)
	}
	address := listener.conn.LocalAddr().(*net.UDPAddr)
	done := make(chan struct{})
	go func() {
		defer close(done)
		run()
	}()
	t.Cleanup(func() {
		module.Stop()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("UDP simulator did not stop")
		}
	})
	return dialUDPTestClient(t, address)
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
