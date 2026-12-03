package telemetry

import (
	"context"

	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/top-coins/pkg/models"
)

type Providers struct {
	TraceProvider *sdktrace.TracerProvider
	LogProvider   *sdklog.LoggerProvider
	Propagator    propagation.TextMapPropagator

	collectorConn *grpc.ClientConn
}

func InitProviders(ctx context.Context, svcName models.ServiceName, address string) (*Providers, error) {
	const fnName = "init telemetry providers"

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	resc, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String(string(svcName)),
		),
	)
	if err != nil {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}

		return nil, errors.Wrap(err, fnName)
	}

	tracerProvider, err := initTracerProvider(ctx, resc, conn)
	if err != nil {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}

		return nil, errors.Wrap(err, fnName)
	}

	loggerProvider, err := initLoggerProvider(ctx, resc, conn)
	if err != nil {
		if downErr := tracerProvider.Shutdown(ctx); downErr != nil {
			err = errors.Join(err, downErr)
		}

		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}

		return nil, errors.Wrap(err, fnName)
	}

	prop := propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)

	return &Providers{
		TraceProvider: tracerProvider,
		LogProvider:   loggerProvider,
		Propagator:    prop,
		collectorConn: conn,
	}, nil
}

func (p *Providers) Shutdown(ctx context.Context) error {
	const fnName = "telemetry providers: shutdown"

	var errs []error
	if p.TraceProvider != nil {
		if err := p.TraceProvider.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if p.LogProvider != nil {
		if err := p.LogProvider.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if p.collectorConn != nil {
		if err := p.collectorConn.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Wrap(errors.Join(errs...), fnName)
}

func initTracerProvider(
	ctx context.Context,
	res *resource.Resource,
	conn *grpc.ClientConn,
) (*sdktrace.TracerProvider, error) {
	const fnName = "init tracer provider"

	traceExporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	processor := sdktrace.NewBatchSpanProcessor(traceExporter)
	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithResource(res),
		sdktrace.WithSpanProcessor(processor),
	)

	return tracerProvider, nil
}

func initLoggerProvider(
	ctx context.Context,
	res *resource.Resource,
	conn *grpc.ClientConn,
) (*sdklog.LoggerProvider, error) {
	const fnName = "init logger provider"

	logExporter, err := otlploggrpc.New(ctx, otlploggrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	processor := sdklog.NewBatchProcessor(logExporter)
	loggerProvider := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(processor),
	)

	return loggerProvider, nil
}
