package fireweather

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const meterName = "github.com/michaelpeterswa/firewx-timescaledb-inserter"

// Metrics reports the health of the compute pipeline and the latest fire danger,
// labelled by station and fuel model.
type Metrics struct {
	hours       metric.Int64Counter
	writeErrors metric.Int64Counter

	sc     metric.Float64Gauge
	erc    metric.Float64Gauge
	bi     metric.Float64Gauge
	ic     metric.Float64Gauge
	spinup metric.Int64Gauge
}

// NewMetrics registers the instruments.
func NewMetrics() (*Metrics, error) {
	meter := otel.Meter(meterName)
	m := &Metrics{}
	var err error

	if m.hours, err = meter.Int64Counter("firewx.hours_processed",
		metric.WithDescription("Hours of weather processed into fire danger")); err != nil {
		return nil, err
	}
	if m.writeErrors, err = meter.Int64Counter("firewx.write_errors",
		metric.WithDescription("Failed writes to the database")); err != nil {
		return nil, err
	}
	if m.sc, err = meter.Float64Gauge("firewx.spread_component",
		metric.WithDescription("Latest spread component")); err != nil {
		return nil, err
	}
	if m.erc, err = meter.Float64Gauge("firewx.energy_release_component",
		metric.WithDescription("Latest energy release component")); err != nil {
		return nil, err
	}
	if m.bi, err = meter.Float64Gauge("firewx.burning_index",
		metric.WithDescription("Latest burning index")); err != nil {
		return nil, err
	}
	if m.ic, err = meter.Float64Gauge("firewx.ignition_component",
		metric.WithDescription("Latest ignition component")); err != nil {
		return nil, err
	}
	if m.spinup, err = meter.Int64Gauge("firewx.spinup",
		metric.WithDescription("Whether the model is still warming up (1) or settled (0)")); err != nil {
		return nil, err
	}
	return m, nil
}

// recordHour counts one processed hour.
func (m *Metrics) recordHour(ctx context.Context, deviceID, fuelModel string) {
	if m == nil {
		return
	}
	m.hours.Add(ctx, 1, metric.WithAttributes(labels(deviceID, fuelModel)...))
}

// recordWriteError counts one failed write.
func (m *Metrics) recordWriteError(ctx context.Context, deviceID, fuelModel string) {
	if m == nil {
		return
	}
	m.writeErrors.Add(ctx, 1, metric.WithAttributes(labels(deviceID, fuelModel)...))
}

// recordRow sets the latest fire danger gauges.
func (m *Metrics) recordRow(ctx context.Context, r *Runner, row rowValues) {
	if m == nil {
		return
	}
	attrs := metric.WithAttributes(labels(r.deviceID, r.fuelModel)...)
	m.sc.Record(ctx, row.sc, attrs)
	m.erc.Record(ctx, row.erc, attrs)
	m.bi.Record(ctx, row.bi, attrs)
	m.ic.Record(ctx, row.ic, attrs)
	spin := int64(0)
	if row.spinup {
		spin = 1
	}
	m.spinup.Record(ctx, spin, attrs)
}

// rowValues is the subset of a fire danger row that the metrics report.
type rowValues struct {
	sc, erc, bi, ic float64
	spinup          bool
}

func labels(deviceID, fuelModel string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("device_id", deviceID),
		attribute.String("fuel_model", fuelModel),
	}
}
