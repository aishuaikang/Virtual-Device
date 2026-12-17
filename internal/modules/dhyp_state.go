package modules

import (
	"math"
	"math/rand/v2"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/protocol"
	"virtual-device-ui/internal/utils"
)

// Each session has its own virtual clock, settings and position. Sampling it
// must never move the aircraft in the analysis simulation or the GPS station.
type dhypState struct {
	settings          protocol.DHYPReport
	mode              string
	demo              bool
	boot, motionStart time.Time
	syncAt, syncUTC   time.Time
}

func newDHYPState(cfg config.DHYPConfig, now time.Time) dhypState {
	return dhypState{
		mode: "fixed", boot: now,
		settings: protocol.DHYPReport{
			DeviceID: cfg.DeviceID, Legacy: cfg.Protocol == config.DHYPProtocolLegacy,
			FixLat: cfg.Position.Lat, FixLon: cfg.Position.Lng, FixAlt: cfg.Altitude,
			Lat: cfg.Position.Lat, Lon: cfg.Position.Lng, Alt: cfg.Altitude,
			Radius: 50, Cycle: 60, Speed: 5, MaxSpeed: 30,
		},
	}
}

func (s *dhypState) apply(c protocol.DHYPCommand, now time.Time) {
	p := &s.settings
	switch c.ID {
	case protocol.DHYPTime:
		// Platform time synchronization affects the displayed clock only.
		s.syncAt, s.syncUTC = now, c.UTC
		return
	case protocol.DHYPDelay:
		p.Delay = c.Delay
		return
	case protocol.DHYPMaxSpeed:
		p.MaxSpeed = c.Speed
		return
	case protocol.DHYPSwitch:
		if p.Active != c.On {
			s.motionStart = now
		}
		p.Active, s.demo = c.On, false
		return
	case protocol.DHYPPosition:
		p.Lat, p.Lon, p.Alt = c.Lat, c.Lon, c.Alt
		s.mode = "fixed"
	case protocol.DHYPCircle:
		p.Radius, p.Cycle, p.CounterClockwise = c.Radius, c.Cycle, c.CounterClockwise
		s.mode = "circle"
	case protocol.DHYPVelocity:
		p.Speed, p.Heading = c.Speed, c.Heading
		p.Acceleration, p.AccHeading = 0, 0
		s.mode = "linear"
	case protocol.DHYPAcceleration:
		p.Acceleration, p.AccHeading = c.Speed, c.Heading
		s.mode = "linear"
	case protocol.DHYPRandom:
		// Older platforms send 710 with zero radius/cycle after 601 even
		// for a fixed location. Preserve the coordinates set by 601.
		s.mode = "fixed"
		if c.On {
			s.mode = "random"
			p.Radius, p.Cycle = c.Radius, c.Cycle
		}
	}
	s.demo, s.motionStart = false, now
}

func (s *dhypState) setDemo(mode string, now time.Time) bool {
	// The local presets follow the same state transitions as a platform
	// command. No control packets leave the simulator.
	switch mode {
	case "circle":
		s.apply(protocol.DHYPCommand{ID: protocol.DHYPCircle, Radius: 50, Cycle: 60}, now)
	case "linear":
		s.apply(protocol.DHYPCommand{ID: protocol.DHYPVelocity, Speed: 5, Heading: 60}, now)
	case "fixed":
		p := &s.settings
		lat, lon := utils.CalculateDestination(p.FixLat, p.FixLon, 80, 120)
		s.apply(protocol.DHYPCommand{ID: protocol.DHYPPosition, Lat: lat, Lon: lon, Alt: p.FixAlt}, now)
	case "off":
	default:
		return false
	}
	s.apply(protocol.DHYPCommand{ID: protocol.DHYPSwitch, On: mode != "off"}, now)
	s.demo = mode != "off"
	return true
}

func (s *dhypState) sample(now time.Time) protocol.DHYPReport {
	r := s.settings
	r.UTC, r.Uptime = now, int(now.Sub(s.boot)/time.Second)
	if !s.syncAt.IsZero() {
		r.UTC = s.syncUTC.Add(now.Sub(s.syncAt))
	}
	if !r.Active {
		r.Lat, r.Lon, r.Alt = r.FixLat, r.FixLon, r.FixAlt
		return r
	}

	seconds := max(0, now.Sub(s.motionStart).Seconds())
	switch s.mode {
	case "circle":
		angle := 360 * (math.Mod(seconds, r.Cycle) / r.Cycle)
		if r.CounterClockwise {
			angle = -angle
		}
		r.Lat, r.Lon = utils.CalculateDestination(r.FixLat, r.FixLon, r.Radius, angle)
		r.Alt = r.FixAlt
	case "linear":
		distance, heading := dhypDisplacement(r, seconds)
		r.Lat, r.Lon = utils.CalculateDestination(r.FixLat, r.FixLon, distance, heading)
		r.Alt = r.FixAlt
	case "random":
		// Derive the sample from the interval, not the UI poll count.
		rng := rand.New(rand.NewPCG(uint64(seconds/r.Cycle), uint64(s.motionStart.UnixNano())))
		r.Lat, r.Lon = utils.CalculateDestination(r.Lat, r.Lon, math.Sqrt(rng.Float64())*r.Radius, 360*rng.Float64())
	}
	return r
}

func dhypDisplacement(r protocol.DHYPReport, seconds float64) (float64, float64) {
	speed := r.Speed
	if r.MaxSpeed > 0 {
		speed = min(speed, r.MaxSpeed)
	}
	if r.Acceleration == 0 {
		return speed * seconds, r.Heading
	}
	// Integrate the velocity vector up to the speed limit, then coast.
	vx, vy := math.Sincos(r.Heading * math.Pi / 180)
	ax, ay := math.Sincos(r.AccHeading * math.Pi / 180)
	t := seconds
	if r.MaxSpeed > 0 {
		along := speed * (vx*ax + vy*ay)
		t = min(t, (math.Sqrt(max(0, along*along+r.MaxSpeed*r.MaxSpeed-speed*speed))-along)/r.Acceleration)
	}
	d := r.Acceleration * t * (seconds - t/2)
	east, north := speed*seconds*vx+d*ax, speed*seconds*vy+d*ay
	return math.Hypot(east, north), math.Atan2(east, north) * 180 / math.Pi
}
