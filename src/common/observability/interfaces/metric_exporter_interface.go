package interfaces

import "go.opentelemetry.io/otel/sdk/metric"

// MetricExporterInterface names the SDK's exporter port, so tests can mock it.
type MetricExporterInterface interface {
	metric.Exporter
}
