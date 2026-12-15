package mocks

import (
	"math"
	"testing"
	"time"
)

func TestRemoteSpeedUsesHeadingAtCommandTime(t *testing.T) {
	now := time.Unix(1700000000, 0)
	g := flightGenerator(&now, 1, false)
	g.SampleFlights()
	d := g.droneList[0]
	previous := d.Direction
	now = now.Add(3 * time.Second)
	_, heading, _ := d.motion.route.at(3 * time.Second)
	if previous == heading {
		t.Fatal("test requires a turn between display and command")
	}
	for _, invalid := range []float64{-1, 31, math.Inf(1), math.NaN()} {
		if found, err := g.SetDroneSpeed(d.runtimeID, invalid); !found || err == nil || d.manualHeading {
			t.Fatalf("accepted invalid speed %v", invalid)
		}
	}
	if found, err := g.SetDroneSpeed(d.runtimeID, 12.5); !found || err != nil {
		t.Fatalf("changing speed: found=%v err=%v", found, err)
	}
	if d.Direction != heading || d.Speed != 12.5 || !d.manualHeading {
		t.Fatalf("speed command rewound heading from %v to %v", heading, d.Direction)
	}
}

func TestRemoteSpeedAtTenTimesWithHover(t *testing.T) {
	now := time.Unix(1700000000, 0)
	g := flightGenerator(&now, 2, true)
	g.SampleFlights()
	flying, held := g.droneList[0], g.droneList[1]
	if found, err := g.SetDroneReporting(flying.runtimeID, reportFixed, 5); !found || err != nil {
		t.Fatalf("set fixed rate: found=%v err=%v", found, err)
	}
	for _, step := range []struct {
		d     *DroneInfo
		speed float64
	}{{flying, 5}, {held, 7.5}, {held, 0}, {held, 0}} {
		if found, err := g.SetDroneSpeed(step.d.runtimeID, step.speed); !found || err != nil {
			t.Fatalf("flight speed %v: found=%v err=%v", step.speed, found, err)
		}
	}
	if err := g.SetFlightSpeed(10); err != nil {
		t.Fatal(err)
	}
	from, stationary := flying.DroneGPS, held.DroneGPS
	now = now.Add(time.Second)
	g.SampleFlights()
	after := g.DroneSnapshots(3000)
	if distance := distanceBetween(from, flying.DroneGPS); math.Abs(distance-50) > 1e-5 ||
		*after[0].Speed != 5 || after[0].ReportMode != reportFixed || after[0].ReportHz != 5 {
		t.Fatalf("at 10x expected 50 metres in 1 s, got %.6f metres, %+v", distance, after[0])
	}
	if *after[1].Speed != 0 || after[1].ResumeSpeed != 7.5 || after[0].ResumeSpeed != 0 || held.DroneGPS != stationary {
		t.Fatalf("hover speed or position not retained per target: %+v", after)
	}
	packet := NewDroneReports(g).Generate(3000)
	did, ok := packet.(*Did)
	if !ok || math.Abs(math.Hypot(did.EastV, did.NorthV)-5) > 1e-6 {
		t.Fatalf("simulation multiplier leaked into report: %v", packet)
	}
	if found, err := g.SetDroneSpeed(held.runtimeID, after[1].ResumeSpeed); !found || err != nil {
		t.Fatalf("continue flight: found=%v err=%v", found, err)
	}
	now = now.Add(time.Second)
	g.SampleFlights()
	if distance := distanceBetween(stationary, held.DroneGPS); math.Abs(distance-75) > 1e-5 || g.DroneSnapshots(3000)[1].ResumeSpeed != 0 {
		t.Fatalf("expected 75 metres after continuing, got %.6f", distance)
	}
}
