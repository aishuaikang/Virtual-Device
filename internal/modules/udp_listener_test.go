package modules

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

type preparedModule interface {
	Prepare() error
	Stop()
}

func TestUDPListenerLifecycle(t *testing.T) {
	for _, kind := range []string{"analysis", "detection"} {
		t.Run(kind, func(t *testing.T) {
			// A real listener keeps the port occupied until the rejected bind.
			address := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
			busy, err := net.ListenUDP("udp4", address)
			if err != nil {
				t.Fatal(err)
			}
			defer busy.Close()
			address = busy.LocalAddr().(*net.UDPAddr)
			cfg := config.DefaultConfig()
			cfg.Analysis.Transport = config.AnalysisTransportUDPServer
			cfg.Analysis.ListenHost, cfg.Analysis.Port = address.IP.String(), address.Port
			cfg.Detection.Host, cfg.Detection.Port = address.IP.String(), address.Port

			newSession := func() (preparedModule, func()) {
				if kind == "analysis" {
					module := NewAnalysisModule(cfg, []int{1}, stubMockGenerator{})
					return module, module.Start
				}
				module := NewDetectionUDPModule(cfg, cfg.Detection, stubMockGenerator{})
				return module, func() {
					if err := module.Start(); err != nil && !errors.Is(err, context.Canceled) {
						t.Errorf("start: %v", err)
					}
				}
			}

			session, _ := newSession()
			defer session.Stop()
			if err := session.Prepare(); err == nil {
				t.Fatal("occupied address was accepted")
			}
			busy.Close()
			if err := session.Prepare(); err != nil {
				t.Fatalf("prepare after failed bind: %v", err)
			}
			if err := session.Prepare(); err != nil {
				t.Fatalf("repeated prepare: %v", err)
			}
			if extra, err := net.ListenUDP("udp4", address); err == nil {
				extra.Close()
				t.Fatal("prepare did not reserve the address")
			}
			// A later module can fail to start. Rollback must not require Start.
			session.Stop()
			if err := session.Prepare(); !errors.Is(err, context.Canceled) {
				t.Fatalf("stopped session reacquired socket: %v", err)
			}

			for range 5 {
				session, run := newSession()
				if err := session.Prepare(); err != nil {
					t.Fatalf("rebind after rollback/stop: %v", err)
				}
				done := make(chan struct{})
				go func() {
					defer close(done)
					run()
				}()
				session.Stop()
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("immediate stop failed to release the reader")
				}
			}
			reopened, err := net.ListenUDP("udp4", address)
			if err != nil {
				t.Fatal(err)
			}
			reopened.Close()
		})
	}
}

func TestAnalysisTCPPrepareDoesNotOpenUDP(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Analysis.ListenHost = "not a host"
	session := NewAnalysisModule(cfg, []int{1}, stubMockGenerator{})
	defer session.Stop()
	if err := session.Prepare(); err != nil {
		t.Fatal(err)
	}
}
