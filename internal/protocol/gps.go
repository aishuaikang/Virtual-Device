package protocol

import (
	"fmt"
	"math"
	"time"
)

// FormatGNGGA reports one fixed station position. Input angles are decimal
// degrees and altitude is in metres above mean sea level.
func FormatGNGGA(at time.Time, latitude, longitude, altitude float64) string {
	lat, ns := nmeaAngle(latitude, 2, "NS")
	lon, ew := nmeaAngle(longitude, 3, "EW")
	body := fmt.Sprintf("GNGGA,%s,%s,%c,%s,%c,1,08,0.9,%.3f,M,0.0,M,,",
		at.UTC().Format("150405.00"), lat, ns, lon, ew, altitude)
	var checksum byte
	for i := range len(body) {
		checksum ^= body[i]
	}
	return fmt.Sprintf("$%s*%02X\r\n", body, checksum)
}

func nmeaAngle(degrees float64, width int, hemispheres string) (string, byte) {
	hemisphere := hemispheres[0]
	if degrees < 0 {
		hemisphere = hemispheres[1]
	}
	// Round before splitting so 59.9999999 minutes rolls into the next degree.
	const scale = 1_000_000
	units := int64(math.Round(math.Abs(degrees) * 60 * scale))
	return fmt.Sprintf("%0*d%02d.%06d", width, units/(60*scale), units/scale%60, units%scale), hemisphere
}
