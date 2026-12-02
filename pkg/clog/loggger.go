package clog

import (
	"log/slog"
	"os"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	sdklog "go.opentelemetry.io/otel/sdk/log"

	"github.com/top-coins/pkg/models"
)

type CustomLogger struct {
	*slog.Logger
}

type customLoggerOptions struct {
	sdkProvider   *sdklog.LoggerProvider
	extraHandlers []slog.Handler
}

type customLoggerOption func(*customLoggerOptions)

func WithTelemetryProvider(provider *sdklog.LoggerProvider) customLoggerOption {
	return func(o *customLoggerOptions) {
		o.sdkProvider = provider
	}
}

func WithExtraHandlers(extraHandlers ...slog.Handler) customLoggerOption {
	return func(o *customLoggerOptions) {
		o.extraHandlers = extraHandlers
	}
}

func NewCustomLogger(
	svcName models.ServiceName,
	env models.Environment,
	opts ...customLoggerOption,
) *CustomLogger {
	var logHanlder slog.Handler

	switch env {
	case models.Dev:
		logHanlder = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelInfo,
		})
	case models.Debug:
		logHanlder = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelDebug,
		})
	default:
		logHanlder = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelInfo,
		})
	}

	if len(opts) == 0 {
		return &CustomLogger{slog.New(logHanlder)}
	}

	options := &customLoggerOptions{}
	for _, opt := range opts {
		opt(options)
	}

	handlers := make([]slog.Handler, 0, len(opts)+1)
	handlers = append(handlers, logHanlder)

	if options.extraHandlers != nil {
		for _, h := range options.extraHandlers {
			if h != nil {
				handlers = append(handlers, h)
			}
		}
	}

	if options.sdkProvider != nil {
		handlers = append(handlers, otelslog.NewHandler(
			string(svcName),
			otelslog.WithLoggerProvider(options.sdkProvider),
		))
	}

	combinedHandler := slog.NewMultiHandler(handlers...).WithAttrs([]slog.Attr{
		slog.String("service_name", string(svcName)),
	})

	return &CustomLogger{slog.New(combinedHandler)}
}

func Attr(key string, value any) slog.Attr {
	val := slog.AnyValue(value)

	if err, ok := value.(error); ok {
		val = slog.AnyValue(err.Error())
	}

	return slog.Attr{
		Key:   key,
		Value: val,
	}
}
