package protocol

import (
	"testing"
	"time"
)

func TestFormatGNGGA(t *testing.T) {
	for _, tc := range []struct {
		name               string
		at                 time.Time
		lat, lng, altitude float64
		want               string
	}{
		{
			"UTC and altitude",
			time.Date(2026, 12, 15, 9, 12, 3, 450_000_000, time.FixedZone("UTC+8", 8*3600)),
			30, 120, 123.45,
			"$GNGGA,011203.45,3000.000000,N,12000.000000,E,1,08,0.9,123.450,M,0.0,M,,*42\r\n",
		},
		{
			"south west and below sea level",
			time.Date(2026, 12, 15, 23, 59, 59, 0, time.UTC),
			-(5 + 59.5/60), -7.5, -12.75,
			"$GNGGA,235959.00,0559.500000,S,00730.000000,W,1,08,0.9,-12.750,M,0.0,M,,*59\r\n",
		},
		{
			"rounding carries minutes into degrees",
			time.Time{},
			89.999999999, 179.999999999, 0,
			"$GNGGA,000000.00,9000.000000,N,18000.000000,E,1,08,0.9,0.000,M,0.0,M,,*43\r\n",
		},
		{
			"minute precision",
			time.Date(2026, 12, 15, 1, 2, 3, 0, time.UTC),
			12 + 34.56789/60, 148 + 55.54321/60, 0,
			"$GNGGA,010203.00,1234.567890,N,14855.543210,E,1,08,0.9,0.000,M,0.0,M,,*4E\r\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatGNGGA(tc.at, tc.lat, tc.lng, tc.altitude); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
