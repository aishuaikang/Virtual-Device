package mocks

import (
	"math"
	"time"

	"virtual-device-ui/internal/utils"
)

// The orbit is evaluated from elapsed simulation time, never from the number
// of reports. Its local east/north offsets are projected onto the sphere.
type flightRoute struct {
	origin                   GPS
	major, minor, offset     float64 // metres
	orientation, phase, rate float64 // radians, radians, radians per simulated second
}

type flightMotion struct {
	route              flightRoute
	routeTime, legTime time.Duration
	legStart           GPS
	returnTime         time.Duration
	returnBearing      float64
	nextSample         time.Time
	pilotTime          time.Duration
	pilotRadius        float64
}

func (m *mockDataGenerator) initFlight(d *DroneInfo, i int) {
	// Each random target gets its own disk. Presets start exactly at the
	// user's coordinate, even when that point is outside the scene.
	r := flightRoute{
		origin:      d.DroneGPS,
		orientation: math.Mod(float64(i)*goldenAngle, 360) * math.Pi / 180,
		major:       min(140, 0.60*m.slotSize()),
		phase:       m.faker.Float64Range(0, 2*math.Pi),
	}
	if !d.sceneBound {
		r.major = min(140, 0.44*m.cfg.MaxDistanceFromCenterPoint)
		r.offset, r.phase = -r.major, 0
	}
	r.minor = r.major * (0.68 + 0.08*float64(i%4))
	r.rate = 2 * math.Pi / float64(76+9*(i%5))
	if r.major > 0 {
		r.rate = min(r.rate, 9/r.major)
		if limit := m.cfg.MaxDirectionChange; limit > 0 {
			// Heading changes fastest at the tips of the long axis.
			r.rate = min(r.rate, limit*math.Pi/180*r.minor/r.major)
		}
	}
	if i%2 != 0 {
		r.rate = -r.rate
	}
	d.motion.route = r
	d.DroneGPS, d.Direction, d.Speed = r.at(0)
	if d.sceneBound && d.PilotGPS != (GPS{}) {
		initial := d.PilotGPS
		d.InitialPilotGPS = &initial
		available := m.cfg.MaxDistanceFromCenterPoint - distanceBetween(initial, GPS(m.cfg.CenterPoint))
		d.motion.pilotRadius = min(2, max(0, available/2))
	}
}

func (r flightRoute) at(elapsed time.Duration) (GPS, float64, float64) {
	angle := r.phase + r.rate*elapsed.Seconds()
	s, c := math.Sincos(angle)
	x, y := r.offset+r.major*c, r.minor*s
	bearing := (r.orientation + math.Atan2(y, x)) * 180 / math.Pi
	p := destination(r.origin, math.Hypot(x, y), bearing)
	vx, vy := -r.major*s*r.rate, r.minor*c*r.rate
	heading := (r.orientation + math.Atan2(vy, vx)) * 180 / math.Pi
	// Transport the local tangent to the aircraft's meridian near the poles.
	if p != r.origin {
		heading += utils.CalculateBearing(p.Lat, p.Lng, r.origin.Lat, r.origin.Lng) + 180 - bearing
	}
	// The chord over a simulated second matches the displacement in the
	// track, regardless of any intermediate reports.
	ms, mc := math.Sincos(angle - r.rate/2)
	speed := 2 * math.Abs(math.Sin(r.rate/2)) * math.Hypot(r.major*ms, r.minor*mc)
	return p, utils.NormalizeAngle(heading), speed
}

func destination(origin GPS, distance, bearing float64) GPS {
	lat, lng := utils.CalculateDestination(origin.Lat, origin.Lng, distance, bearing)
	return GPS{Lat: lat, Lng: lng}
}

func distanceBetween(a, b GPS) float64 {
	return utils.CalculateDistance(a.Lat, a.Lng, b.Lat, b.Lng)
}

// Keep the automatic route paused during manual control. Resuming flies back
// to its departure point instead of snapping a manually moved target onto it.
func (d *DroneInfo) changeFlightMode(manual bool) {
	f := &d.motion
	if manual || d.manualHeading {
		f.legStart, f.legTime, f.returnTime = d.DroneGPS, 0, 0
	}
	if !manual && d.manualHeading {
		target, _, _ := f.route.at(f.routeTime)
		f.returnBearing = utils.CalculateBearing(d.DroneGPS.Lat, d.DroneGPS.Lng, target.Lat, target.Lng)
		f.returnTime = time.Duration(distanceBetween(d.DroneGPS, target) / returnSpeed * float64(time.Second))
	}
	d.manualHeading = manual
}

const returnSpeed = 9.0 // metres per simulated second

func (d *DroneInfo) move(elapsed time.Duration) {
	if elapsed <= 0 {
		return
	}
	f := &d.motion
	if f.pilotRadius > 0 && d.PilotGPS != (GPS{}) {
		d.movePilot(elapsed)
	}
	start := d.DroneGPS
	d.LastGPS = &start
	if d.manualHeading {
		f.legTime += elapsed
		d.DroneGPS = destination(f.legStart, d.Speed*f.legTime.Seconds(), d.Direction)
		return
	}

	remaining := elapsed
	if f.legTime < f.returnTime {
		travel := min(remaining, f.returnTime-f.legTime)
		remaining -= travel
		f.legTime += travel
		d.DroneGPS = destination(f.legStart, returnSpeed*f.legTime.Seconds(), f.returnBearing)
		d.Direction = f.returnBearing
	}
	if remaining > 0 {
		f.routeTime += remaining
		d.DroneGPS, d.Direction, d.Speed = f.route.at(f.routeTime)
	}
	if remaining < elapsed {
		// Account for the portion of the step spent returning to the route.
		d.Speed = min(10, distanceBetween(start, d.DroneGPS)/elapsed.Seconds())
	}
}

// Generated pilots walk a few metres near their starting point. A fixed or
// missing pilot location remains unchanged. The orbit stays inside the scene.
func (d *DroneInfo) movePilot(elapsed time.Duration) {
	const rate = 2 * math.Pi / 240
	f := &d.motion
	f.pilotTime += elapsed
	phase := f.pilotTime.Seconds() * rate
	s, c := math.Sincos(phase)
	x, y := f.pilotRadius*(c-1), f.pilotRadius*s
	start := d.PilotGPS
	d.LastPilotGPS = &start
	d.PilotGPS = destination(*d.InitialPilotGPS, math.Hypot(x, y), math.Atan2(y, x)*180/math.Pi)
	d.PilotDirection = utils.NormalizeAngle(phase*180/math.Pi + 90)
	d.PilotSpeed = rate * f.pilotRadius
}
