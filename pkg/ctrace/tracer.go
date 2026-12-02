package ctrace

import (
	"context"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/top-coins/pkg/models"
)

type CustomTracer struct {
	t trace.Tracer
}

func NewCustomTracer(
	svcName models.ServiceName,
	tracerProvider *sdktrace.TracerProvider,
	opts ...trace.TracerOption,
) *CustomTracer {
	tr := tracerProvider.Tracer(string(svcName), opts...)

	return &CustomTracer{tr}
}

// StartNewSpan creates a span and a context.Context containing the newly-created span.
//
// If the context.Context provided in `ctx` contains a Span then the newly-created
// Span will be a child of that span, otherwise it will be a root span.
func (tr *CustomTracer) StartNewSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return tr.t.Start(ctx, name, opts...)
}

// StartNewRootSpan creates a new root span and a context.Context containing the newly-created span.
func (tr *CustomTracer) StartNewRootSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	hasNewRootOpt := false
	newOpts := make([]trace.SpanStartOption, 0, len(opts)+1)
	for _, opt := range opts {
		if opt == nil {
			continue
		}

		newOpts = append(newOpts, opt)
		if opt == trace.WithNewRoot() {
			hasNewRootOpt = true
		}
	}

	if !hasNewRootOpt {
		opts = append(opts, trace.WithNewRoot())
	}

	return tr.t.Start(ctx, name, opts...)
}

func SpanFromCtx(ctx context.Context) trace.Span {
	return trace.SpanFromContext(ctx)
}

func FailSpan(span trace.Span, err error) {
	if span == nil || err == nil {
		return
	}

	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}
