// Package fireweather runs the National Fire Danger Rating System over the Davis
// weather in TimescaleDB. It wires the firewx driver to the read and write side
// and shares one loop between the backfill mode and the run mode.
package fireweather

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	firewx "alpineworks.io/firewx"
	"alpineworks.io/firewx/nfdrs"

	"github.com/michaelpeterswa/firewx-timescaledb-inserter/internal/config"
	"github.com/michaelpeterswa/firewx-timescaledb-inserter/internal/timescale"
)

// backfillChunk bounds how much history one read pulls into memory, and how much
// progress a crash can lose, because the runner checkpoints after each chunk.
const backfillChunk = 7 * 24 * time.Hour

// Runner drives the fire danger computation for one station and fuel model.
type Runner struct {
	cfg    *config.Config
	db     *timescale.Client
	driver *nfdrs.Driver

	deviceID  string
	fuelModel string
	rainSize  float64
	metrics   *Metrics

	// cold is true when there is no saved state, so the runner counts the
	// spin-up hours. A resumed runner is already warm.
	cold      bool
	processed int
}

// NewRunner builds the driver from the config and restores its state from the
// database if a checkpoint exists.
func NewRunner(ctx context.Context, cfg *config.Config, db *timescale.Client, metrics *Metrics) (*Runner, error) {
	fm, err := fuelModelByCode(cfg.FuelModel)
	if err != nil {
		return nil, err
	}

	driver := nfdrs.NewDriver(nfdrs.Config{
		FuelModel:        fm,
		Latitude:         cfg.Latitude,
		SlopeClass:       cfg.SlopeClass,
		KBDIThreshold:    cfg.KBDIThreshold,
		MeanAnnualPrecip: firewx.Inches(cfg.MeanAnnualPrecip),
		AnnualHerb:       cfg.AnnualHerb,
		RegObsHour:       cfg.RegObsHour,
		LSTOffset:        cfg.LSTOffset,
	})

	r := &Runner{
		cfg:       cfg,
		db:        db,
		driver:    driver,
		deviceID:  cfg.DeviceID,
		fuelModel: cfg.FuelModel,
		rainSize:  cfg.RainSizeInches,
		metrics:   metrics,
		cold:      true,
	}

	blob, ok, err := db.LoadState(ctx, r.deviceID, r.fuelModel)
	if err != nil {
		return nil, err
	}
	if ok {
		var state nfdrs.DriverState
		if err := json.Unmarshal(blob, &state); err != nil {
			return nil, fmt.Errorf("unmarshal saved state: %w", err)
		}
		if err := driver.SetState(state); err != nil {
			return nil, fmt.Errorf("restore saved state: %w", err)
		}
		r.cold = false
		slog.Info("restored driver state", slog.String("device_id", r.deviceID), slog.String("fuel_model", r.fuelModel))
	}
	return r, nil
}

// Backfill processes the configured historical range in chunks, oldest first.
func (r *Runner) Backfill(ctx context.Context) error {
	from, to, err := r.backfillRange(ctx)
	if err != nil {
		return err
	}
	slog.Info("backfill started",
		slog.Time("from", from), slog.Time("to", to),
		slog.String("device_id", r.deviceID), slog.String("fuel_model", r.fuelModel))

	for from.Before(to) {
		chunkEnd := from.Add(backfillChunk)
		if chunkEnd.After(to) {
			chunkEnd = to
		}
		n, err := r.processWindow(ctx, from, chunkEnd)
		if err != nil {
			return err
		}
		slog.Info("backfill chunk done", slog.Time("through", chunkEnd), slog.Int("hours", n))
		from = chunkEnd
	}
	slog.Info("backfill complete")
	return nil
}

// Run resumes from the last written hour and processes new hours on the scrape
// interval until the context is cancelled.
func (r *Runner) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.cfg.ScrapeInterval)
	defer ticker.Stop()

	for {
		if err := r.catchUp(ctx); err != nil {
			slog.Error("catch up failed", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// catchUp processes every hour written since the last fire danger row.
func (r *Runner) catchUp(ctx context.Context) error {
	last, ok, err := r.db.LatestTime(ctx, r.deviceID, r.fuelModel)
	if err != nil {
		return err
	}
	from := last.Add(time.Hour)
	if !ok {
		// No history yet: start from now and warm up live.
		from = time.Now().UTC().Truncate(time.Hour)
		slog.Warn("no prior fire danger; starting cold from now", slog.Time("from", from))
	}
	to := time.Now().UTC()
	if !from.Before(to) {
		return nil
	}
	n, err := r.processWindow(ctx, from, to)
	if err != nil {
		return err
	}
	if n > 0 {
		slog.Info("processed new hours", slog.Int("hours", n), slog.Time("through", to))
	}
	return nil
}

// processWindow reads one window of hourly weather, runs it through the driver,
// writes the output, then checkpoints the driver state.
func (r *Runner) processWindow(ctx context.Context, from, to time.Time) (int, error) {
	readings, err := r.db.ReadHourly(ctx, r.deviceID, from, to)
	if err != nil {
		return 0, err
	}

	var lastTime time.Time
	for _, reading := range readings {
		obs := reading.ToObs(r.rainSize)
		if !r.driver.Update(obs) {
			slog.Debug("skipped incomplete hour", slog.Time("time", reading.Time))
			continue
		}
		st := r.driver.State()
		row := r.row(st, reading.Time)
		if err := r.withTimeout(ctx, func(c context.Context) error { return r.db.UpsertFireDanger(c, row) }); err != nil {
			r.metrics.recordWriteError(ctx, r.deviceID, r.fuelModel)
			return 0, err
		}
		r.processed++
		r.metrics.recordHour(ctx, r.deviceID, r.fuelModel)
		r.metrics.recordRow(ctx, r, rowValues{
			sc: row.SpreadComponent, erc: row.EnergyReleaseComponent,
			bi: row.BurningIndex, ic: row.IgnitionComponent, spinup: row.Spinup,
		})
		lastTime = reading.Time
	}

	if !lastTime.IsZero() {
		if err := r.checkpoint(ctx, lastTime); err != nil {
			return len(readings), err
		}
	}
	return len(readings), nil
}

// row builds a fire danger row from the driver state.
func (r *Runner) row(st nfdrs.DriverState, t time.Time) timescale.FireDangerRow {
	return timescale.FireDangerRow{
		Time:                   t,
		DeviceID:               r.deviceID,
		FuelModel:              r.fuelModel,
		MC1:                    st.MC1,
		MC10:                   st.MC10,
		MC100:                  st.MC100,
		MC1000:                 st.MC1000,
		MCHerb:                 st.MCHerb,
		MCWoody:                st.MCWood,
		FuelTemp:               st.FuelTemp,
		KBDI:                   st.KBDIValue,
		GSI:                    st.GSIValue,
		SpreadComponent:        st.Indices.SpreadComponent,
		EnergyReleaseComponent: st.Indices.EnergyReleaseComponent,
		BurningIndex:           st.Indices.BurningIndex,
		IgnitionComponent:      st.Indices.IgnitionComponent,
		Spinup:                 r.cold && r.processed < r.cfg.SpinupHours,
	}
}

// checkpoint saves the driver state, so a restart resumes without the spin-up.
func (r *Runner) checkpoint(ctx context.Context, at time.Time) error {
	st := r.driver.State()
	blob, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	return r.withTimeout(ctx, func(c context.Context) error {
		return r.db.SaveState(c, r.deviceID, r.fuelModel, at, st.SchemaVersion, blob)
	})
}

// withTimeout runs a database operation with the insert timeout, detached from
// the parent's cancellation so a shutdown does not abandon a write mid-flight.
func (r *Runner) withTimeout(ctx context.Context, fn func(context.Context) error) error {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.InsertTimeout)
	defer cancel()
	return fn(cctx)
}

// backfillRange resolves the configured backfill window.
func (r *Runner) backfillRange(ctx context.Context) (time.Time, time.Time, error) {
	to := time.Now().UTC()
	if r.cfg.BackfillTo != "" {
		t, err := time.Parse(time.RFC3339, r.cfg.BackfillTo)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("parse FIREWX_BACKFILL_TO: %w", err)
		}
		to = t
	}
	if r.cfg.BackfillFrom == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("FIREWX_BACKFILL_FROM is required for backfill")
	}
	from, err := time.Parse(time.RFC3339, r.cfg.BackfillFrom)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parse FIREWX_BACKFILL_FROM: %w", err)
	}
	return from, to, nil
}

// fuelModelByCode returns the standard NFDRS2016 fuel model for a letter.
func fuelModelByCode(code string) (nfdrs.FuelModel, error) {
	switch code {
	case "V":
		return nfdrs.FuelModelV, nil
	case "W":
		return nfdrs.FuelModelW, nil
	case "X":
		return nfdrs.FuelModelX, nil
	case "Y":
		return nfdrs.FuelModelY, nil
	case "Z":
		return nfdrs.FuelModelZ, nil
	default:
		return nfdrs.FuelModel{}, fmt.Errorf("unknown fuel model %q (want V, W, X, Y, or Z)", code)
	}
}
