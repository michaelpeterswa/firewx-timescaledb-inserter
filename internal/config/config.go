package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	LogLevel string `env:"LOG_LEVEL" envDefault:"error"`

	TimescaleConnString string `env:"TIMESCALE_CONN_STRING,required"`

	// Mode selects the run mode: "run" processes new hours on a schedule and
	// resumes from the saved state; "backfill" processes a historical range in
	// one pass.
	Mode string `env:"FIREWX_MODE" envDefault:"run"`

	// DeviceID is the sensors.vantagepro2plus.device_id to read.
	DeviceID string `env:"FIREWX_DEVICE_ID,required"`

	// FuelModel is the NFDRS2016 fuel model letter: V, W, X, Y, or Z.
	FuelModel string `env:"FIREWX_FUEL_MODEL" envDefault:"Y"`

	// Latitude is the site latitude in decimal degrees, for the day length.
	Latitude float64 `env:"FIREWX_LATITUDE,required"`

	// SlopeClass is the slope steepness class, 1 to 5.
	SlopeClass int `env:"FIREWX_SLOPE_CLASS" envDefault:"1"`

	// KBDIThreshold is the drought index above which the drought fuel load
	// starts. A value at or above 800 disables the drought load.
	KBDIThreshold float64 `env:"FIREWX_KBDI_THRESHOLD" envDefault:"800"`

	// MeanAnnualPrecip is the mean annual rainfall in inches, for the drought
	// index.
	MeanAnnualPrecip float64 `env:"FIREWX_MEAN_ANNUAL_PRECIP" envDefault:"40"`

	// AnnualHerb sets whether the herbaceous fuel is annual.
	AnnualHerb bool `env:"FIREWX_ANNUAL_HERB" envDefault:"true"`

	// RegObsHour is the hour of the daily observation in local standard time.
	RegObsHour int `env:"FIREWX_REG_OBS_HOUR" envDefault:"13"`

	// LSTOffset is the fixed offset from UTC that defines local standard time.
	LSTOffset time.Duration `env:"FIREWX_LST_OFFSET" envDefault:"-8h"`

	// RainSizeInches is the depth of one tipping-bucket count, in inches. The
	// Davis rain fields are tip counts, so the code multiplies by this value to
	// get depth. Set it to 1 if the source already stores depth in inches.
	RainSizeInches float64 `env:"FIREWX_RAIN_SIZE" envDefault:"0.01"`

	// SpinupHours is the number of hours from a cold start that carry the spinup
	// flag. The 1000-hour stick needs about six weeks to settle, so its indices
	// are not yet valid before then.
	SpinupHours int `env:"FIREWX_SPINUP_HOURS" envDefault:"1100"`

	// BackfillFrom and BackfillTo bound the backfill range, as RFC3339. An empty
	// BackfillTo means the present.
	BackfillFrom string `env:"FIREWX_BACKFILL_FROM"`
	BackfillTo   string `env:"FIREWX_BACKFILL_TO"`

	// ScrapeInterval is how often the run mode checks for new hours.
	ScrapeInterval time.Duration `env:"SCRAPE_INTERVAL" envDefault:"1h"`

	// InsertTimeout bounds one database write.
	InsertTimeout time.Duration `env:"INSERT_TIMEOUT" envDefault:"30s"`

	MetricsEnabled bool `env:"METRICS_ENABLED" envDefault:"true"`
	MetricsPort    int  `env:"METRICS_PORT" envDefault:"8081"`

	Local bool `env:"LOCAL" envDefault:"false"`

	TracingEnabled    bool    `env:"TRACING_ENABLED" envDefault:"false"`
	TracingSampleRate float64 `env:"TRACING_SAMPLERATE" envDefault:"0.01"`
	TracingService    string  `env:"TRACING_SERVICE" envDefault:"firewx-timescaledb-inserter"`
	TracingVersion    string  `env:"TRACING_VERSION"`
}

func NewConfig() (*Config, error) {
	var cfg Config

	err := env.Parse(&cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	return &cfg, nil
}
