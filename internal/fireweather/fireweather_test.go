package fireweather

import (
	"context"
	"testing"
	"time"

	"alpineworks.io/firewx/nfdrs"

	"github.com/michaelpeterswa/firewx-timescaledb-inserter/internal/config"
)

// TestFuelModelByCode checks that each letter maps to the matching standard
// fuel model, and that an unknown letter is an error.
func TestFuelModelByCode(t *testing.T) {
	cases := map[string]rune{"V": 'V', "W": 'W', "X": 'X', "Y": 'Y', "Z": 'Z'}
	for code, want := range cases {
		fm, err := fuelModelByCode(code)
		if err != nil {
			t.Errorf("fuelModelByCode(%q): %v", code, err)
			continue
		}
		if fm.Code != want {
			t.Errorf("fuelModelByCode(%q).Code = %c, want %c", code, fm.Code, want)
		}
	}
	if _, err := fuelModelByCode("Q"); err == nil {
		t.Errorf("expected an error for an unknown fuel model")
	}
}

// TestBackfillRange checks the parsing of the backfill window.
func TestBackfillRange(t *testing.T) {
	r := &Runner{cfg: &config.Config{
		BackfillFrom: "2026-04-15T00:00:00Z",
		BackfillTo:   "2026-08-02T00:00:00Z",
	}}
	from, to, err := r.backfillRange(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !from.Equal(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("from: got %v", from)
	}
	if !to.Equal(time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("to: got %v", to)
	}

	// A missing start is an error.
	empty := &Runner{cfg: &config.Config{}}
	if _, _, err := empty.backfillRange(context.Background()); err == nil {
		t.Errorf("expected an error when FIREWX_BACKFILL_FROM is empty")
	}
}

// TestRowSpinupFlag checks that the spinup flag is set only during the cold
// start, within the spinup window.
func TestRowSpinupFlag(t *testing.T) {
	newRunner := func(cold bool, processed int) *Runner {
		return &Runner{
			cfg:       &config.Config{SpinupHours: 1100},
			deviceID:  "dev",
			fuelModel: "Y",
			cold:      cold,
			processed: processed,
		}
	}
	when := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	st := nfdrs.DriverState{MC10: 8.5, Indices: nfdrs.Indices{EnergyReleaseComponent: 40}}

	// Cold, inside the window: spinup.
	if row := newRunner(true, 100).row(st, when); !row.Spinup {
		t.Errorf("expected spinup during the cold start window")
	}
	// Cold, past the window: not spinup.
	if row := newRunner(true, 1200).row(st, when); row.Spinup {
		t.Errorf("did not expect spinup past the window")
	}
	// Warm (resumed): never spinup.
	if row := newRunner(false, 0).row(st, when); row.Spinup {
		t.Errorf("did not expect spinup on a resumed runner")
	}

	// The row carries the values through.
	row := newRunner(false, 0).row(st, when)
	if row.MC10 != 8.5 || row.EnergyReleaseComponent != 40 || row.DeviceID != "dev" || row.FuelModel != "Y" {
		t.Errorf("row did not carry the values: %+v", row)
	}
}
