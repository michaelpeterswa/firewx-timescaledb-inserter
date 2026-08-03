package vantagepro2plus

import (
	"math"
	"testing"
	"time"
)

func closeTo(t *testing.T, got, want, tol float64, what string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %v, want %v (tol %v)", what, got, want, tol)
	}
}

// TestToObs checks the unit conversions from the Davis native units to the
// firewx observation, including the tipping-bucket rain count.
func TestToObs(t *testing.T) {
	when := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	r := Reading{
		Time:           when,
		TemperatureF:   68, // 20 C
		Humidity:       40,
		WindSpeedMPH:   10, // 4.4704 m/s
		SolarRadiation: 500,
		RainCount:      5, // 5 counts * 0.01 in = 0.05 in = 1.27 mm
	}
	o := r.ToObs(0.01)

	if !o.Time.Equal(when) {
		t.Errorf("time: got %v, want %v", o.Time, when)
	}

	temp, ok := o.Temperature.Get()
	if !ok {
		t.Fatal("temperature absent")
	}
	closeTo(t, float64(temp), 20, 1e-9, "temperature C")

	rh, ok := o.RelativeHumidity.Get()
	if !ok {
		t.Fatal("humidity absent")
	}
	closeTo(t, float64(rh), 40, 1e-9, "humidity")

	wind, ok := o.WindSpeed.Get()
	if !ok {
		t.Fatal("wind absent")
	}
	closeTo(t, float64(wind), 4.4704, 1e-3, "wind m/s")

	solar, ok := o.SolarRadiation.Get()
	if !ok {
		t.Fatal("solar absent")
	}
	closeTo(t, float64(solar), 500, 1e-9, "solar")

	precip, ok := o.Precipitation.Get()
	if !ok {
		t.Fatal("precip absent")
	}
	closeTo(t, float64(precip), 1.27, 1e-6, "precip mm")

	// The barometric pressure is deliberately absent, so the Nelson sticks use
	// their fixed default.
	if o.Pressure.Valid() {
		t.Errorf("expected the pressure to be absent")
	}
}

// TestToObsRainSizeOne checks that a rain size of 1 treats the rain field as a
// depth in inches, for a source that already stores depth.
func TestToObsRainSizeOne(t *testing.T) {
	r := Reading{RainCount: 0.2} // already inches
	o := r.ToObs(1)
	precip, ok := o.Precipitation.Get()
	if !ok {
		t.Fatal("precip absent")
	}
	// 0.2 in = 5.08 mm
	closeTo(t, float64(precip), 5.08, 1e-6, "precip mm")
}
