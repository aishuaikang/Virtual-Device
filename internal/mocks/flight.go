package mocks

import (
	"errors"
	"math"
	"time"

	"virtual-device-ui/internal/utils"
)

// FlightSource exposes simulated motion independently of report generation.
type FlightSource interface {
	SetFlightSpeed(multiplier int) error
	SampleFlights()
	FlightTracks(after map[string]int64) map[string][]FlightPoint
}

// FlightPoint records the simulator's own position, including for targets that
// omit coordinates in their reports. At is a real Unix millisecond cursor.
// SimulatedAt is the Unix millisecond value of the shared simulation clock.
type FlightPoint struct {
	At          int64   `json:"at"`
	SimulatedAt int64   `json:"simulated_at"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	Heading     float64 `json:"heading"`
	Speed       float64 `json:"speed"`
}

// A speed change anchors a new linear segment. All aircraft, including new
// arrivals after a refresh, share this timeline. Report timers use m.now().
type flightClock struct {
	wall, simulated time.Time
	speed           int
}

func (c flightClock) at(now time.Time) time.Time {
	if c.wall.IsZero() {
		return now
	}
	return c.simulated.Add(now.Sub(c.wall) * time.Duration(c.speed))
}

func (m *mockDataGenerator) SetFlightSpeed(multiplier int) error {
	switch multiplier {
	case 1, 2, 5, 10:
	default:
		return errors.New("飞行倍速仅支持 1×、2×、5× 和 10×")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	// A clock correction must not move the rate boundary behind an already
	// emitted position.
	if now.Before(m.clock.wall) {
		now = m.clock.wall
	}
	for _, drone := range m.droneList {
		if now.Before(drone.lastMotionAt) {
			now = drone.lastMotionAt
		}
	}
	for _, drone := range m.droneList {
		m.advanceDrone(drone, now)
	}
	m.clock = flightClock{wall: now, simulated: m.clock.at(now), speed: multiplier}
	return nil
}

const (
	flightWindow = 5 * time.Minute
	flightLimit  = int(flightWindow/time.Second) + 1
)

// The ring belongs to one DroneInfo. Replacing a target also drops its history.
type flightHistory struct {
	points []FlightPoint
	oldest int
}

func (h *flightHistory) at(i int) FlightPoint {
	return h.points[(h.oldest+i)%len(h.points)]
}

func (h *flightHistory) add(p FlightPoint) {
	if len(h.points) == flightLimit {
		h.points[h.oldest] = p
		h.oldest = (h.oldest + 1) % flightLimit
		return
	}
	if n := len(h.points); n == cap(h.points) {
		grown := make([]FlightPoint, n, min(flightLimit, 2*n+1))
		copy(grown, h.points)
		h.points = grown
	}
	h.points = append(h.points, p)
}

func validFlightPosition(p GPS) bool {
	return p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180
}

// SampleFlights advances the same motion used by reports, without fabricating
// an outgoing sample, altering lastSample or touching the reporting deadlines.
func (m *mockDataGenerator) SampleFlights() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	for _, drone := range m.droneList {
		m.advanceDrone(drone, now)
	}
}

// Every consumer advances through the same one-second simulation grid. A
// packet between two grid points uses the exact position at its send time.
func (m *mockDataGenerator) advanceDrone(d *DroneInfo, now time.Time) {
	if !validFlightPosition(d.DroneGPS) || !now.After(d.lastMotionAt) {
		return
	}
	prev := d.lastMotionAt
	d.lastMotionAt = now
	end := m.clock.at(now)
	// A shuffled reporting pass can leave a target waiting for two scans.
	interval := min(time.Duration(m.cfg.MaxPushSpeed)*time.Millisecond, flightWindow)
	maxGap := min(flightWindow, max(10*time.Second, time.Duration(2*len(m.droneList))*interval))
	if prev.IsZero() || now.Sub(prev) > maxGap {
		// A suspended app resumes from its last position without fabricating
		// movement during the gap.
		pos := d.DroneGPS
		d.LastGPS = &pos
		d.motion.nextSample = end.Add(time.Second)
		d.recordFlight(now, end)
		return
	}
	current := m.clock.at(prev)
	// Large batches can legitimately have a long interval between reports.
	// Skip expired points in one step so work stays bounded by the ring size.
	if expired := end.Add(-flightWindow).Sub(d.motion.nextSample); expired > 0 {
		skip := (expired + time.Second - time.Nanosecond).Truncate(time.Second)
		d.motion.nextSample = d.motion.nextSample.Add(skip)
		lastSkipped := d.motion.nextSample.Add(-time.Second)
		d.move(lastSkipped.Sub(current))
		current = lastSkipped
	}
	for !d.motion.nextSample.After(end) {
		next := d.motion.nextSample
		d.move(next.Sub(current))
		at := now.Add(-end.Sub(next) / time.Duration(max(1, m.clock.speed)))
		d.recordFlight(at, next)
		d.motion.nextSample = next.Add(time.Second)
		current = next
	}
	d.move(end.Sub(current))
}

func (d *DroneInfo) recordFlight(wall, simulated time.Time) {
	at := wall.UnixMilli()
	if n := len(d.flight.points); n > 0 && at <= d.flight.at(n-1).At {
		return
	}
	heading := utils.NormalizeAngle(d.Direction)
	if !validFlightPosition(d.DroneGPS) || math.IsNaN(heading) || math.IsNaN(d.Speed) || math.IsInf(d.Speed, 0) {
		return
	}
	d.flight.add(FlightPoint{
		At: at, SimulatedAt: simulated.UnixMilli(), Lat: d.DroneGPS.Lat, Lng: d.DroneGPS.Lng,
		Heading: heading, Speed: d.Speed,
	})
}

// FlightTracks returns chronological copies for explicitly requested runtime
// IDs. A cursor is exclusive; missing, expired and up-to-date IDs are omitted.
func (m *mockDataGenerator) FlightTracks(after map[string]int64) map[string][]FlightPoint {
	tracks := make(map[string][]FlightPoint)
	if len(after) == 0 {
		return tracks
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	oldest := m.clock.at(m.now()).Add(-flightWindow).UnixMilli()
	for _, drone := range m.droneList {
		cursor, ok := after[drone.runtimeID]
		if !ok {
			continue
		}
		// A poll normally needs only the newest point.
		h := &drone.flight
		n := len(h.points)
		first := n
		for first > 0 {
			point := h.at(first - 1)
			if point.At <= cursor || point.SimulatedAt < oldest {
				break
			}
			first--
		}
		if first == n {
			continue
		}
		points := make([]FlightPoint, n-first)
		for i := range points {
			points[i] = h.at(first + i)
		}
		tracks[drone.runtimeID] = points
	}
	return tracks
}
