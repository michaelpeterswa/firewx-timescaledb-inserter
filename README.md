# firewx-timescaledb-inserter

Computes US National Fire Danger Rating System (NFDRS2016) fire danger from a
Davis Vantage Pro 2 Plus and writes it into TimescaleDB.

Unlike the other `-timescaledb-inserter` collectors, this one is a compute
pipeline rather than a device poller: it **reads** the weather from
`sensors.vantagepro2plus`, runs it through the
[firewx](https://github.com/alpineworks/firewx) models, and **writes** the fire
danger back into `sensors.fire_danger`.

```
sensors.vantagepro2plus ──(time_bucket 1h)──▶ firewx.Obs ──▶ nfdrs.Driver ──▶ sensors.fire_danger
                                                                   │
                                                          Driver.State() ──▶ sensors.nfdrs_state
```

## Why it keeps state

The model is stateful. The four Nelson dead fuel moisture sticks carry hours of
history, and the 1000-hour stick needs about six weeks to settle from a cold
start before the energy release component is trustworthy. So the driver's state
is checkpointed to `sensors.nfdrs_state` after every batch, and a restart
resumes from it instead of repeating the spin-up.

## Modes

- **`backfill`** processes a historical range in one pass, oldest first, in
  weekly chunks. The rows in the first ~6 weeks carry a `spinup` flag, because
  the 1000-hour stick has not settled yet.
- **`run`** resumes from the last written hour and processes new hours on the
  scrape interval.

Run `backfill` once over your history, then leave `run` going.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `TIMESCALE_CONN_STRING` | *required* | PostgreSQL/TimescaleDB connection string. Connect as the `firewx` role. |
| `FIREWX_MODE` | `run` | `run` or `backfill`. |
| `FIREWX_DEVICE_ID` | *required* | The `sensors.vantagepro2plus.device_id` to read. |
| `FIREWX_FUEL_MODEL` | `Y` | NFDRS2016 fuel model: `V`, `W`, `X`, `Y`, or `Z`. |
| `FIREWX_LATITUDE` | *required* | Site latitude in decimal degrees. |
| `FIREWX_SLOPE_CLASS` | `1` | Slope steepness class, 1 to 5. |
| `FIREWX_KBDI_THRESHOLD` | `800` | Drought index above which the drought fuel load starts. `800` disables it. |
| `FIREWX_MEAN_ANNUAL_PRECIP` | `40` | Mean annual rainfall in inches, for the drought index. |
| `FIREWX_ANNUAL_HERB` | `true` | Whether the herbaceous fuel is annual. |
| `FIREWX_REG_OBS_HOUR` | `13` | Daily observation hour in local standard time. |
| `FIREWX_LST_OFFSET` | `-8h` | Fixed offset from UTC for local standard time. |
| `FIREWX_RAIN_SIZE` | `0.01` | Depth of one tipping-bucket count, in inches. Set to `1` if the source already stores depth. |
| `FIREWX_SPINUP_HOURS` | `1100` | Hours from a cold start flagged as spin-up. |
| `FIREWX_BACKFILL_FROM` | | Backfill start, RFC3339. Required for `backfill`. |
| `FIREWX_BACKFILL_TO` | | Backfill end, RFC3339. Empty means now. |
| `SCRAPE_INTERVAL` | `1h` | How often `run` checks for new hours. |
| `INSERT_TIMEOUT` | `30s` | Timeout for one database write. |
| `LOG_LEVEL` | `error` | `debug`, `info`, `warn`, or `error`. |
| `METRICS_ENABLED` / `METRICS_PORT` | `true` / `8081` | Prometheus metrics endpoint. |
| `TRACING_ENABLED` / `TRACING_SAMPLERATE` | `false` / `0.01` | OpenTelemetry tracing. |

### The rain units

The Davis rain fields are tipping-bucket **counts**, not depth. The code
multiplies the count by `FIREWX_RAIN_SIZE` (inches per count) to get depth.
A US collector is `0.01` inch per count. Confirm your `rain_size` against the
data before trusting the precipitation, because it drives the fuel moisture.

### The barometric pressure

The pressure is deliberately left out of the model. NFDRS drives the Nelson
sticks at a fixed pressure, so passing the measured pressure would diverge from
the reference. The Davis barometer is still useful on the dashboard.

## Metrics

Prometheus metrics on `METRICS_PORT`, labelled by `device_id` and `fuel_model`:

| Metric | Type | Description |
| --- | --- | --- |
| `firewx_hours_processed` | counter | Hours of weather turned into fire danger. |
| `firewx_write_errors` | counter | Failed writes to the database. |
| `firewx_spread_component` | gauge | Latest spread component. |
| `firewx_energy_release_component` | gauge | Latest energy release component. |
| `firewx_burning_index` | gauge | Latest burning index. |
| `firewx_ignition_component` | gauge | Latest ignition component. |
| `firewx_spinup` | gauge | `1` while warming up, `0` once settled. |

Plus the standard Go runtime and host metrics from `ootel`.

## Database

The output tables and the `firewx` role live in the migrations repository. See
[lfprocks/timescale-migrations#6](https://github.com/lfprocks/timescale-migrations/issues/6):

- `sensors.fire_danger` — the hourly output (hypertable).
- `sensors.nfdrs_state` — the driver checkpoint (JSONB).
- the `firewx` role — reads `vantagepro2plus`, writes `fire_danger`, and reads
  and writes `nfdrs_state`.

## Development

This depends on `alpineworks.io/firewx/nfdrs` at a version with
`Driver.State`/`SetState`. That is on `main` but not yet in a published tag, so
`go.mod` bridges to the sibling `firewx` checkout with a `replace`. Keep that
checkout on `main`. Once nfdrs is released, remove the `replace` and pin the
version.
