package engine

import (
	"sync"
	"testing"
	"time"
)

func TestFlightSamplingWithoutPeer(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	state := assertSessions(t, e, "detection", "analysis")
	signal, drone := state.DroneGroups[0].Drones[0], state.DroneGroups[1].Drones[0]
	assertSignalOnly(t, e, signal)
	cursors := map[string]int64{signal.ID: 0, drone.ID: 0, "unknown": 0}
	initial := e.FlightTracks(cursors)
	if len(initial) != 1 || len(initial[drone.ID]) == 0 || len(e.FlightTracks(nil)) != 0 {
		t.Fatalf("expected only the requested analysis track, got %+v", initial)
	}
	last := initial[drone.ID][len(initial[drone.ID])-1]
	cursors[drone.ID] = last.At
	if err := e.StopModule("detection"); err != nil {
		t.Fatal(err)
	}
	speed := 3.0
	if err := e.SetDroneFlight(drone.ID, 90, &speed, true); err != nil {
		t.Fatal(err)
	}

	// The remaining analysis session advances without a peer or a fabricated report.
	deadline := time.Now().Add(4 * time.Second)
	for {
		next := e.FlightTracks(cursors)
		if points := next[drone.ID]; len(points) != 0 {
			point := points[len(points)-1]
			if len(next) != 1 || points[0].At <= last.At || point.Heading != 90 || point.Speed != speed || point.Lng <= last.Lng {
				t.Fatalf("unexpected analysis update: previous=%+v next=%+v", last, next)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sampling did not advance: %v", next)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := e.GetStatus().DroneGroups[0].Drones[0]; got.ID != drone.ID || got.SampleAt != "" {
		t.Fatalf("stopping detection replaced analysis or generated a report: %+v", got)
	}
	if err := e.StartModule("detection", cfg); err != nil {
		t.Fatal(err)
	}
	if old := e.FlightTracks(map[string]int64{drone.ID: 0}); len(old[drone.ID]) < 2 || old[drone.ID][0] != initial[drone.ID][0] {
		t.Fatalf("restarting detection lost analysis history: %v", old)
	}

	if err := e.StopModule("analysis"); err != nil {
		t.Fatal(err)
	}
	if len(e.FlightTracks(map[string]int64{drone.ID: 0})) != 0 {
		t.Fatal("stopped analysis session retained flight points")
	}
	assertNoDroneControl(t, e, drone.ID)
	if err := e.StartModule("analysis", cfg); err != nil {
		t.Fatal(err)
	}
	fresh := e.GetStatus().DroneGroups[1].Drones[0]
	tracks := e.FlightTracks(map[string]int64{drone.ID: 0, fresh.ID: 0})
	if fresh.ID == drone.ID || len(tracks) != 1 || len(tracks[fresh.ID]) == 0 || fresh.Manual {
		t.Fatalf("analysis restart reused flight or control state: %+v %+v", fresh, tracks)
	}
	assertNoDroneControl(t, e, drone.ID)
	if err := e.SetDroneHeading(fresh.ID, 180, true); err != nil {
		t.Fatalf("new analysis target is not controllable: %v", err)
	}
	e.Stop()
	if len(e.FlightTracks(map[string]int64{fresh.ID: 0})) != 0 {
		t.Fatal("retained a stopped session")
	}
}

func TestAnalysisFlightSpeedLifecycle(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	for _, name := range []string{"", "detection"} {
		if name != "" {
			if err := e.StartModule(name, cfg); err != nil {
				t.Fatal(err)
			}
		}
		if e.SetFlightSpeed(2) == nil || e.GetStatus().FlightSpeed != 1 {
			t.Fatalf("changed flight speed without analysis (running %q)", name)
		}
	}
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	status := assertSessions(t, e, "detection", "analysis")
	if status.FlightSpeed != 1 {
		t.Fatalf("initial flight speed = %d", status.FlightSpeed)
	}
	drone := status.DroneGroups[1].Drones[0]
	if err := e.SetDroneReporting(drone.ID, "fixed", 5); err != nil {
		t.Fatal(err)
	}
	for _, multiplier := range []int{2, 5, 1, 10} {
		if err := e.SetFlightSpeed(multiplier); err != nil {
			t.Fatal(err)
		}
		status := e.GetStatus()
		now := status.DroneGroups[1].Drones[0]
		if status.FlightSpeed != multiplier || now.ID != drone.ID || now.ReportHz != 5 || now.ReportMode != "fixed" {
			t.Fatalf("%dx changed reporting or replaced the target: %+v", multiplier, status)
		}
	}
	for _, multiplier := range []int{-1, 0, 3, 20} {
		if e.SetFlightSpeed(multiplier) == nil || e.GetStatus().FlightSpeed != 10 {
			t.Fatalf("invalid %dx changed the session", multiplier)
		}
	}
	if err := e.StopModule("detection"); err != nil || e.GetStatus().FlightSpeed != 10 {
		t.Fatalf("stopping detection changed analysis speed: %v", err)
	}
	e.Stop()
	if e.GetStatus().FlightSpeed != 1 || e.SetFlightSpeed(5) == nil {
		t.Fatal("stopped session retained flight speed or accepted a change")
	}
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	if status := assertSessions(t, e, "detection", "analysis"); status.FlightSpeed != 1 {
		t.Fatalf("restarted analysis at %dx", status.FlightSpeed)
	}
}

func TestEmptyTargetListsDoNotFabricateFlights(t *testing.T) {
	cfg := dualSessionConfig(t)
	cfg.Detections[0].DroneCount, cfg.Analysis.DroneCount = 0, 0
	e := New()
	t.Cleanup(e.Stop)
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	if err := e.SetFlightSpeed(2); err != nil {
		t.Fatal(err)
	}
	status := assertSessions(t, e, "detection", "analysis")
	if status.DroneCount != 0 || len(status.DroneGroups) != 0 || status.FlightSpeed != 2 ||
		len(e.FlightTracks(map[string]int64{"unknown": 0})) != 0 {
		t.Fatalf("unexpected empty session: %+v", status)
	}
	assertNoDroneControl(t, e, "unknown")
}

func TestConcurrentFlightSpeedAndGlobalLifecycle(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 10 {
				if err := e.Start(cfg); err != nil {
					t.Errorf("global start: %v", err)
					return
				}
				e.Stop()
			}
		})
	}
	wg.Go(func() {
		for range 50 {
			// A stop can win the lock before any of these calls.
			_ = e.SetFlightSpeed(5)
			status := e.GetStatus()
			if status.FlightSpeed != 1 && (!status.Running || status.FlightSpeed != 5) {
				t.Errorf("inconsistent speed while toggling simulation: %+v", status)
			}
			if status.Running {
				if len(status.DroneGroups) != 2 {
					t.Errorf("partially published global start: %+v", status)
					return
				}
				_ = e.FlightTracks(map[string]int64{status.DroneGroups[1].Drones[0].ID: 0})
			}
		}
	})
	wg.Wait()
	assertSessions(t, e)
}
