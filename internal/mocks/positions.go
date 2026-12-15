package mocks

import (
	"math"

	"virtual-device-ui/internal/utils"
)

// The legacy scene format uses an all-zero pair for a missing target or
// pilot. A point on either axis is valid, as is a scene centered at (0, 0).
func (m *mockDataGenerator) initialPositions(i int) (drone, pilot GPS, sceneBound bool) {
	if i < m.predefinedCount {
		preset := m.cfg.PredefinedDrones[i]
		drone, pilot = GPS(preset.DroneGPS), GPS(preset.PilotGPS)
		if !validFlightPosition(pilot) {
			pilot = GPS{}
		}
		if drone != (GPS{}) && validFlightPosition(drone) {
			return drone, pilot, false
		}
		if pilot != (GPS{}) {
			return m.nearby(pilot), pilot, false
		}
	}
	drone = m.scenePosition(i)
	if i >= m.predefinedCount && m.faker.IntN(10) < 6 {
		pilot = m.nearby(drone)
		if distanceBetween(pilot, GPS(m.cfg.CenterPoint)) > m.cfg.MaxDistanceFromCenterPoint {
			pilot = drone
		}
	}
	return drone, pilot, true
}

const goldenAngle = 137.50776405

// The golden-angle spiral separates slot centres by more than the diameter
// of an orbit. The outer margin keeps the entire route inside the scene.
func (m *mockDataGenerator) slotSize() float64 {
	if len(m.droneList) <= 1 {
		return m.cfg.MaxDistanceFromCenterPoint
	}
	return m.cfg.MaxDistanceFromCenterPoint / (math.Sqrt(float64(len(m.droneList))-0.5) + 0.7)
}

func (m *mockDataGenerator) scenePosition(i int) GPS {
	center := GPS(m.cfg.CenterPoint)
	if len(m.droneList) <= 1 {
		return center
	}
	distance := m.slotSize() * math.Sqrt(float64(i)+0.5)
	return destination(center, distance, m.layoutPhase+float64(i)*goldenAngle)
}

func (m *mockDataGenerator) nearby(origin GPS) GPS {
	distance := min(5, 0.05*m.cfg.MaxDistanceFromCenterPoint) * m.faker.Float64Range(0.4, 1)
	lat, lng := utils.CalculateDestination(origin.Lat, origin.Lng, distance, m.faker.Float64Range(0, 360))
	return GPS{Lat: lat, Lng: lng}
}
