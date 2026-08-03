// Package vantagepro2plus maps a Davis Vantage Pro 2 Plus reading from the
// sensors.vantagepro2plus table into a firewx.Obs.
package vantagepro2plus

import (
	"time"

	firewx "alpineworks.io/firewx"
)

// Reading is one hourly-bucketed row from sensors.vantagepro2plus, with only the
// columns the fire danger models need. The units are the Davis native units:
// Fahrenheit, miles per hour, watts per square metre, and tipping-bucket counts.
type Reading struct {
	Time time.Time

	// TemperatureF is the air temperature (F).
	TemperatureF float64
	// Humidity is the relative humidity (percent).
	Humidity float64
	// WindSpeedMPH is the wind speed (mph). Use the 10-minute average.
	WindSpeedMPH float64
	// SolarRadiation is the irradiance (W/m2).
	SolarRadiation float64
	// RainCount is the rainfall over the hour, in tipping-bucket counts.
	RainCount float64
}

// ToObs maps the reading to a firewx.Obs. The rainSizeInches value is the depth
// of one bucket count; the code multiplies the count by it to get the depth. The
// barometric pressure is left absent, so the Nelson sticks use their fixed
// default, which matches the National Fire Danger Rating System.
func (r Reading) ToObs(rainSizeInches float64) firewx.Obs {
	return firewx.Obs{
		Time:             r.Time,
		Temperature:      firewx.Some(firewx.Fahrenheit(r.TemperatureF).Celsius()),
		RelativeHumidity: firewx.Some(firewx.Percent(r.Humidity)),
		WindSpeed:        firewx.Some(firewx.MilesPerHour(r.WindSpeedMPH).MetersPerSecond()),
		SolarRadiation:   firewx.Some(firewx.WattsPerSquareMeter(r.SolarRadiation)),
		Precipitation:    firewx.Some(firewx.Inches(r.RainCount * rainSizeInches).Millimeters()),
	}
}
