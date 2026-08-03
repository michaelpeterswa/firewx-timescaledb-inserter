// Package timescale reads the Davis weather from TimescaleDB, writes the
// computed fire danger, and stores the driver checkpoint.
package timescale

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/michaelpeterswa/firewx-timescaledb-inserter/internal/vantagepro2plus"
)

// Client is a TimescaleDB connection pool.
type Client struct {
	Pool *pgxpool.Pool
}

// NewClient opens a connection pool and pings the database.
func NewClient(ctx context.Context, connString string) (*Client, error) {
	cfg, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Client{Pool: pool}, nil
}

// Close releases the pool.
func (c *Client) Close() { c.Pool.Close() }

//go:embed queries/read_hourly.pgsql
var readHourly string

// ReadHourly returns the hourly-bucketed readings for a device over the range
// [from, to), ordered by time. Each bucket takes the last reading of the hour.
func (c *Client) ReadHourly(ctx context.Context, deviceID string, from, to time.Time) ([]vantagepro2plus.Reading, error) {
	rows, err := c.Pool.Query(ctx, readHourly, deviceID, from, to)
	if err != nil {
		return nil, fmt.Errorf("read hourly: %w", err)
	}
	defer rows.Close()

	var out []vantagepro2plus.Reading
	for rows.Next() {
		var r vantagepro2plus.Reading
		if err := rows.Scan(&r.Time, &r.TemperatureF, &r.Humidity, &r.WindSpeedMPH, &r.SolarRadiation, &r.RainCount); err != nil {
			return nil, fmt.Errorf("scan reading: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// FireDangerRow is one hour of computed fire danger, ready to write to
// sensors.fire_danger.
type FireDangerRow struct {
	Time      time.Time
	DeviceID  string
	FuelModel string

	MC1      float64
	MC10     float64
	MC100    float64
	MC1000   float64
	MCHerb   float64
	MCWoody  float64
	FuelTemp float64

	KBDI float64
	GSI  float64

	SpreadComponent        float64
	EnergyReleaseComponent float64
	BurningIndex           float64
	IgnitionComponent      float64

	Spinup bool
}

//go:embed queries/upsert_fire_danger.pgsql
var upsertFireDanger string

// UpsertFireDanger writes one hour of output. It is idempotent on
// (device_id, time), so a re-run of an overlapping range is safe.
func (c *Client) UpsertFireDanger(ctx context.Context, r FireDangerRow) error {
	_, err := c.Pool.Exec(ctx, upsertFireDanger,
		r.Time, r.DeviceID, r.FuelModel,
		r.MC1, r.MC10, r.MC100, r.MC1000,
		r.MCHerb, r.MCWoody, r.FuelTemp,
		r.KBDI, r.GSI,
		r.SpreadComponent, r.EnergyReleaseComponent, r.BurningIndex, r.IgnitionComponent,
		r.Spinup,
	)
	if err != nil {
		return fmt.Errorf("upsert fire danger: %w", err)
	}
	return nil
}

//go:embed queries/latest_fire_danger.pgsql
var latestFireDanger string

// LatestTime returns the time of the most recent fire danger row for a device
// and fuel model. The second return is false when there is no row yet.
func (c *Client) LatestTime(ctx context.Context, deviceID, fuelModel string) (time.Time, bool, error) {
	var t time.Time
	err := c.Pool.QueryRow(ctx, latestFireDanger, deviceID, fuelModel).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("latest fire danger: %w", err)
	}
	return t, true, nil
}

//go:embed queries/load_state.pgsql
var loadState string

// LoadState returns the saved driver state for a device and fuel model. The
// second return is false when there is no saved state.
func (c *Client) LoadState(ctx context.Context, deviceID, fuelModel string) ([]byte, bool, error) {
	var state []byte
	err := c.Pool.QueryRow(ctx, loadState, deviceID, fuelModel).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("load state: %w", err)
	}
	return state, true, nil
}

//go:embed queries/save_state.pgsql
var saveState string

// SaveState writes the driver checkpoint, replacing any earlier one for the
// device and fuel model.
func (c *Client) SaveState(ctx context.Context, deviceID, fuelModel string, updatedAt time.Time, schemaVersion int, state []byte) error {
	_, err := c.Pool.Exec(ctx, saveState, deviceID, fuelModel, updatedAt, schemaVersion, state)
	if err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	return nil
}
