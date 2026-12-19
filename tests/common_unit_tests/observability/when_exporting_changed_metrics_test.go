package observability_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/6022-labs/agentic-identity-directory/src/common/observability"
	interfaces_mocks "github.com/6022-labs/agentic-identity-directory/tests/common_mocks/observability_mocks/interfaces_mocks"
	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/mock/gomock"
)

type WhenExportingChangedMetricsTestingSuite struct {
	sut *observability.ChangedMetricExporter

	mockMetricExporter *interfaces_mocks.MockMetricExporterInterface
}

func WhenExportingChangedMetricsBeforeEach(t *testing.T) *WhenExportingChangedMetricsTestingSuite {
	mockMetricExporter := interfaces_mocks.NewMockMetricExporterInterface(gomock.NewController(t))

	return &WhenExportingChangedMetricsTestingSuite{
		sut:                observability.NewChangedMetricExporter(mockMetricExporter),
		mockMetricExporter: mockMetricExporter,
	}
}

func newResourceMetrics(data metricdata.Aggregation) *metricdata.ResourceMetrics {
	return &metricdata.ResourceMetrics{ScopeMetrics: []metricdata.ScopeMetrics{{
		Scope:   instrumentation.Scope{Name: "scope"},
		Metrics: []metricdata.Metrics{{Name: "requests", Data: data}},
	}}}
}

// newSum is collected now, so two equal sums still differ by their time.
func newSum(temporality metricdata.Temporality, value int64, route string) metricdata.Sum[int64] {
	return metricdata.Sum[int64]{
		Temporality: temporality,
		IsMonotonic: true,
		DataPoints: []metricdata.DataPoint[int64]{{
			Attributes: attribute.NewSet(attribute.String("route", route)),
			Time:       time.Now(),
			Value:      value,
		}},
	}
}

func newHistogram(count uint64) metricdata.Histogram[float64] {
	return metricdata.Histogram[float64]{
		Temporality: metricdata.CumulativeTemporality,
		DataPoints:  []metricdata.HistogramDataPoint[float64]{{Time: time.Now(), Count: count}},
	}
}

func TestWhenExportingChangedMetrics(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cumulative := metricdata.CumulativeTemporality

	t.Run("Given metrics never exported", func(t *testing.T) {
		t.Parallel()

		t.Run("Should export them", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			metrics := newResourceMetrics(newSum(cumulative, 1, "/a"))
			suite.mockMetricExporter.EXPECT().Export(ctx, metrics).Return(nil)

			assert.NoError(t, suite.sut.Export(ctx, metrics))
		})
	})

	t.Run("Given a sum equal to the last exported one", func(t *testing.T) {
		t.Parallel()

		t.Run("Should not export it again", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil).Times(1)

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a"))))
			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a"))))
		})
	})

	t.Run("Given a sum that grew since the last export", func(t *testing.T) {
		t.Parallel()

		t.Run("Should export it", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil).Times(2)

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a"))))
			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 2, "/a"))))
		})
	})

	t.Run("Given a new series with the same value as an exported one", func(t *testing.T) {
		t.Parallel()

		t.Run("Should export it", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil).Times(2)

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a"))))
			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/b"))))
		})
	})

	t.Run("Given a histogram equal to the last exported one", func(t *testing.T) {
		t.Parallel()

		t.Run("Should not export it again", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil).Times(1)

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newHistogram(3))))
			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newHistogram(3))))
		})
	})

	t.Run("Given a histogram measured again since the last export", func(t *testing.T) {
		t.Parallel()

		t.Run("Should export it", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil).Times(2)

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newHistogram(3))))
			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newHistogram(4))))
		})
	})

	t.Run("Given a delta sum equal to the last exported one", func(t *testing.T) {
		t.Parallel()

		t.Run("Should export it, as it counts new measurements", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil).Times(2)

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(metricdata.DeltaTemporality, 1, "/a"))))
			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(metricdata.DeltaTemporality, 1, "/a"))))
		})
	})

	t.Run("Given an export that failed", func(t *testing.T) {
		t.Parallel()

		errCollectorDown := errors.New("collector down")

		t.Run("Should return the exporter's error", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(errCollectorDown)

			err := suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a")))

			assert.ErrorIs(t, err, errCollectorDown)
		})

		t.Run("Should export the same metrics on the next attempt", func(t *testing.T) {
			t.Parallel()

			suite := WhenExportingChangedMetricsBeforeEach(t)
			gomock.InOrder(
				suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(errCollectorDown),
				suite.mockMetricExporter.EXPECT().Export(ctx, gomock.Any()).Return(nil),
			)
			_ = suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a")))

			assert.NoError(t, suite.sut.Export(ctx, newResourceMetrics(newSum(cumulative, 1, "/a"))))
		})
	})
}
