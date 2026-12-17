package modules

import (
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

func TestDHYPDemoSamplingDoesNotAdvanceTheClock(t *testing.T) {
	start := time.Unix(1700000000, 0)
	cfg := config.DHYPConfig{Position: &config.GPS{Lat: 12, Lng: 34}, Altitude: 45}
	for _, mode := range []string{"circle", "linear", "fixed"} {
		t.Run(mode, func(t *testing.T) {
			demo := newDHYPState(cfg, start)
			if !demo.setDemo(mode, start) {
				t.Fatal("demo unavailable")
			}
			// The main and detached windows poll independently.
			noPolling := demo
			first := demo.sample(start)
			later := start.Add(7 * time.Second)
			for now := start; now.Before(later); now = now.Add(250 * time.Millisecond) {
				demo.sample(now)
			}
			got := demo.sample(later)
			if got != noPolling.sample(later) || got != demo.sample(later) {
				t.Fatal("sampling frequency changed the simulated position")
			}
			moved := got.Lat != first.Lat || got.Lon != first.Lon
			if moved != (mode != "fixed") || got.Alt != cfg.Altitude {
				t.Fatalf("unexpected motion from (%v, %v) to (%v, %v, %v)", first.Lat, first.Lon, got.Lat, got.Lon, got.Alt)
			}
			demo.setDemo("off", later)
			idle := demo.sample(later.Add(time.Minute))
			if idle.Active || demo.demo || idle.Lat != cfg.Position.Lat || idle.Lon != cfg.Position.Lng || idle.Alt != cfg.Altitude {
				t.Fatal("stopping the demo did not restore the station position")
			}
		})
	}
}
