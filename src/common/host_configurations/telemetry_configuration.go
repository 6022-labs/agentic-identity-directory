package host_configurations

import (
	"context"

	"github.com/6022-labs/agentic-identity-directory/src/common/observability"
	"github.com/6022-labs/agentic-identity-directory/src/common/settings"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	logglobal "go.opentelemetry.io/otel/log/global"
	metricapi "go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.34.0"
	"go.uber.org/dig"
	"go.uber.org/multierr"
	"go.uber.org/zap"
)

// TelemetryOption adds what one service needs to the shared setup; that service defines its own With... functions.
type TelemetryOption func(*telemetryOptions)

type telemetryOptions struct {
	instanceIdAliases     []string
	spanProcessors        []sdktrace.SpanProcessor
	meterProviderWrappers []func(metricapi.MeterProvider) metricapi.MeterProvider
}

// ConfigureTelemetry wires the global OTel SDK from settings and returns a shutdown func (noop when disabled).
func ConfigureTelemetry(
	container *dig.Container,
	serviceName string,
	options ...TelemetryOption,
) func(context.Context) error {
	shutdown := func(ctx context.Context) error { return nil }

	var extras telemetryOptions
	for _, option := range options {
		option(&extras)
	}

	if err := container.Provide(settings.NewTelemetrySettings); err != nil {
		panic(err)
	}

	err := container.Invoke(func(telemetrySettings *settings.TelemetrySettings, logger *zap.Logger) error {
		if telemetrySettings == nil || !telemetrySettings.Enabled {
			logger.Info("OpenTelemetry telemetry disabled")
			return nil
		}

		ctx := context.Background()

		exporters, err := observability.NewOtlpExporterFactory(telemetrySettings).Build(ctx)
		if err != nil {
			logger.Error("Failed to create OTLP exporters", zap.Error(err))
			return err
		}

		credMode := "tls"
		if telemetrySettings.Insecure {
			credMode = "insecure"
		}

		authMode := "none"
		if telemetrySettings.AuthScheme != settings.TelemetryAuthSchemeNone {
			authMode = telemetrySettings.AuthScheme

			if telemetrySettings.Insecure {
				logger.Warn("telemetry credential sent over an insecure connection")
			}
		}

		// Tags every signal with the emitting instance and environment so a shared Grafana can filter by them.
		resourceAttributes := []attribute.KeyValue{
			semconv.ServiceName(serviceName),
			semconv.ServiceNamespace("agentic"),
			semconv.ServiceInstanceID(telemetrySettings.InstanceId),
			semconv.DeploymentEnvironmentName(telemetrySettings.Environment),
		}
		for _, alias := range extras.instanceIdAliases {
			resourceAttributes = append(resourceAttributes, attribute.String(alias, telemetrySettings.InstanceId))
		}

		res, err := resource.New(ctx,
			resource.WithSchemaURL(semconv.SchemaURL),
			resource.WithAttributes(resourceAttributes...),
		)
		if err != nil {
			logger.Error("Failed to build telemetry resource", zap.Error(err))
			return err
		}

		var tracerProviderOptions []sdktrace.TracerProviderOption
		for _, spanProcessor := range extras.spanProcessors {
			tracerProviderOptions = append(tracerProviderOptions, sdktrace.WithSpanProcessor(spanProcessor))
		}
		tp := sdktrace.NewTracerProvider(append(
			tracerProviderOptions,
			sdktrace.WithBatcher(exporters.Trace),
			sdktrace.WithResource(res),
		)...)

		mp := metric.NewMeterProvider(
			metric.WithReader(metric.NewPeriodicReader(observability.NewChangedMetricExporter(exporters.Metric))),
			metric.WithResource(res),
		)

		lp := log.NewLoggerProvider(
			log.WithProcessor(log.NewBatchProcessor(exporters.Log)),
			log.WithResource(res),
		)

		otel.SetTracerProvider(tp)
		var meterProvider metricapi.MeterProvider = mp
		for _, wrap := range extras.meterProviderWrappers {
			meterProvider = wrap(meterProvider)
		}
		otel.SetMeterProvider(meterProvider)
		logglobal.SetLoggerProvider(lp)
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{},
			propagation.Baggage{},
		))

		shutdown = func(ctx context.Context) error {
			var shutdownErr error
			if err := tp.Shutdown(ctx); err != nil {
				shutdownErr = multierr.Append(shutdownErr, err)
			}
			if err := mp.Shutdown(ctx); err != nil {
				shutdownErr = multierr.Append(shutdownErr, err)
			}
			if err := lp.Shutdown(ctx); err != nil {
				shutdownErr = multierr.Append(shutdownErr, err)
			}
			return shutdownErr
		}

		logger.Info("OpenTelemetry telemetry enabled",
			zap.String("protocol", string(telemetrySettings.Protocol)),
			zap.String("endpoint", telemetrySettings.Endpoint),
			zap.String("service", serviceName),
			zap.String("creds", credMode),
			zap.String("auth", authMode),
		)
		return nil
	})
	if err != nil {
		panic(err)
	}

	return shutdown
}
