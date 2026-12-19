package observability

import (
	"context"
	"maps"

	"github.com/6022-labs/agentic-identity-directory/src/common/observability/interfaces"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// ChangedMetricExporter skips unchanged metrics: a host that sleeps without outbound traffic would never sleep.
type ChangedMetricExporter struct {
	interfaces.MetricExporterInterface
	// exported holds the values of the last successful export.
	exported metricSnapshot
}

func NewChangedMetricExporter(metricExporter interfaces.MetricExporterInterface) *ChangedMetricExporter {
	return &ChangedMetricExporter{MetricExporterInterface: metricExporter}
}

func (e *ChangedMetricExporter) Export(ctx context.Context, resourceMetrics *metricdata.ResourceMetrics) error {
	current := metricSnapshot{}
	isComparable := current.read(resourceMetrics)
	if isComparable && maps.Equal(current, e.exported) {
		return nil
	}
	if err := e.MetricExporterInterface.Export(ctx, resourceMetrics); err != nil {
		return err
	}
	e.exported = current
	return nil
}

type metricSeries struct {
	scope      string
	name       string
	attributes attribute.Distinct
}

// metricSnapshot maps each series to its value, or to its measurement count for a histogram.
type metricSnapshot map[metricSeries]any

// read returns false when equal values would not prove that nothing was measured, as with delta temporality.
func (s metricSnapshot) read(resourceMetrics *metricdata.ResourceMetrics) bool {
	for _, scopeMetrics := range resourceMetrics.ScopeMetrics {
		for _, metrics := range scopeMetrics.Metrics {
			if !s.readAggregation(metricSeries{scope: scopeMetrics.Scope.Name, name: metrics.Name}, metrics.Data) {
				return false
			}
		}
	}
	return true
}

func (s metricSnapshot) readAggregation(series metricSeries, aggregation metricdata.Aggregation) bool {
	temporality := metricdata.CumulativeTemporality
	switch data := aggregation.(type) {
	case metricdata.Gauge[int64]:
		for _, point := range data.DataPoints {
			s.add(series, point.Attributes, point.Value)
		}
	case metricdata.Gauge[float64]:
		for _, point := range data.DataPoints {
			s.add(series, point.Attributes, point.Value)
		}
	case metricdata.Sum[int64]:
		temporality = data.Temporality
		for _, point := range data.DataPoints {
			s.add(series, point.Attributes, point.Value)
		}
	case metricdata.Sum[float64]:
		temporality = data.Temporality
		for _, point := range data.DataPoints {
			s.add(series, point.Attributes, point.Value)
		}
	case metricdata.Histogram[int64]:
		temporality = data.Temporality
		for _, point := range data.DataPoints {
			s.add(series, point.Attributes, point.Count)
		}
	case metricdata.Histogram[float64]:
		temporality = data.Temporality
		for _, point := range data.DataPoints {
			s.add(series, point.Attributes, point.Count)
		}
	default:
		return false
	}
	return temporality == metricdata.CumulativeTemporality
}

func (s metricSnapshot) add(series metricSeries, attributes attribute.Set, value any) {
	series.attributes = attributes.Equivalent()
	s[series] = value
}
