package observability

import (
	"context"
	"crypto/tls"
	"fmt"

	"github.com/6022-labs/agentic-identity-directory/src/common/settings"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	metricgrpc "go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	metrichttp "go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc/credentials"
)

// OtlpExporters holds one exporter per signal, all speaking the configured OTLP protocol.
type OtlpExporters struct {
	Trace  sdktrace.SpanExporter
	Metric metric.Exporter
	Log    log.Exporter
}

// OtlpExporterFactory builds the OTLP exporters over gRPC or HTTP from the telemetry settings.
type OtlpExporterFactory struct {
	telemetrySettings *settings.TelemetrySettings
}

func NewOtlpExporterFactory(telemetrySettings *settings.TelemetrySettings) *OtlpExporterFactory {
	return &OtlpExporterFactory{telemetrySettings: telemetrySettings}
}

func (f *OtlpExporterFactory) Build(ctx context.Context) (*OtlpExporters, error) {
	if f.telemetrySettings.Protocol == settings.TelemetryProtocolHttp {
		return f.newHttpExporters(ctx)
	}
	return f.newGrpcExporters(ctx)
}

func (f *OtlpExporterFactory) newGrpcExporters(ctx context.Context) (*OtlpExporters, error) {
	traceOpts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(f.telemetrySettings.Endpoint)}
	logOpts := []otlploggrpc.Option{otlploggrpc.WithEndpoint(f.telemetrySettings.Endpoint)}
	metricOpts := []metricgrpc.Option{metricgrpc.WithEndpoint(f.telemetrySettings.Endpoint)}

	if f.telemetrySettings.Insecure {
		traceOpts = append(traceOpts, otlptracegrpc.WithInsecure())
		logOpts = append(logOpts, otlploggrpc.WithInsecure())
		metricOpts = append(metricOpts, metricgrpc.WithInsecure())
	} else {
		creds := credentials.NewTLS(&tls.Config{})
		traceOpts = append(traceOpts, otlptracegrpc.WithTLSCredentials(creds))
		logOpts = append(logOpts, otlploggrpc.WithTLSCredentials(creds))
		metricOpts = append(metricOpts, metricgrpc.WithTLSCredentials(creds))
	}

	if headers := f.headers(); headers != nil {
		traceOpts = append(traceOpts, otlptracegrpc.WithHeaders(headers))
		logOpts = append(logOpts, otlploggrpc.WithHeaders(headers))
		metricOpts = append(metricOpts, metricgrpc.WithHeaders(headers))
	}

	traceExporter, err := otlptracegrpc.New(ctx, traceOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP gRPC trace exporter: %w", err)
	}

	logExporter, err := otlploggrpc.New(ctx, logOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP gRPC log exporter: %w", err)
	}

	metricExporter, err := metricgrpc.New(ctx, metricOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP gRPC metric exporter: %w", err)
	}

	return &OtlpExporters{Trace: traceExporter, Metric: metricExporter, Log: logExporter}, nil
}

func (f *OtlpExporterFactory) newHttpExporters(ctx context.Context) (*OtlpExporters, error) {
	traceOpts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(f.telemetrySettings.Endpoint)}
	logOpts := []otlploghttp.Option{otlploghttp.WithEndpoint(f.telemetrySettings.Endpoint)}
	metricOpts := []metrichttp.Option{metrichttp.WithEndpoint(f.telemetrySettings.Endpoint)}

	if f.telemetrySettings.Insecure {
		traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
		logOpts = append(logOpts, otlploghttp.WithInsecure())
		metricOpts = append(metricOpts, metrichttp.WithInsecure())
	} else {
		tlsConfig := &tls.Config{}
		traceOpts = append(traceOpts, otlptracehttp.WithTLSClientConfig(tlsConfig))
		logOpts = append(logOpts, otlploghttp.WithTLSClientConfig(tlsConfig))
		metricOpts = append(metricOpts, metrichttp.WithTLSClientConfig(tlsConfig))
	}

	if headers := f.headers(); headers != nil {
		traceOpts = append(traceOpts, otlptracehttp.WithHeaders(headers))
		logOpts = append(logOpts, otlploghttp.WithHeaders(headers))
		metricOpts = append(metricOpts, metrichttp.WithHeaders(headers))
	}

	traceExporter, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP HTTP trace exporter: %w", err)
	}

	logExporter, err := otlploghttp.New(ctx, logOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP HTTP log exporter: %w", err)
	}

	metricExporter, err := metrichttp.New(ctx, metricOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP HTTP metric exporter: %w", err)
	}

	return &OtlpExporters{Trace: traceExporter, Metric: metricExporter, Log: logExporter}, nil
}

// headers returns the collector auth header, nil when telemetry sends no credential.
func (f *OtlpExporterFactory) headers() map[string]string {
	header, ok := f.telemetrySettings.AuthorizationHeader()
	if !ok {
		return nil
	}
	return map[string]string{"authorization": header}
}
