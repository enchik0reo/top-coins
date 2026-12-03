package models

import (
	"context"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/propagation"
)

type HeadersCarrier []kafka.Header

func (hc *HeadersCarrier) Get(key string) string {
	for _, h := range *hc {
		if h.Key == key {
			return string(h.Value)
		}
	}

	return ""
}

func (hc *HeadersCarrier) Set(key, val string) {
	for i, h := range *hc {
		if h.Key == key {
			(*hc)[i].Value = []byte(val)
			return
		}
	}

	*hc = append(*hc, kafka.Header{Key: key, Value: []byte(val)})
}

func (hc *HeadersCarrier) Keys() []string {
	keys := make([]string, 0, len(*hc))
	for _, h := range *hc {
		keys = append(keys, h.Key)
	}

	return keys
}

func InjectTraceContextInKafkaHeaders(
	ctx context.Context,
	prop propagation.TextMapPropagator,
	headers []kafka.Header,
) []kafka.Header {
	carrier := HeadersCarrier(headers)
	propagation.TraceContext{}.Inject(ctx, &carrier)
	return []kafka.Header(carrier)
}

func ExtractTraceContextFromKafkaHeaders(
	ctx context.Context,
	prop propagation.TextMapPropagator,
	headers []kafka.Header,
) context.Context {
	carrier := HeadersCarrier(headers)
	return propagation.TraceContext{}.Extract(ctx, &carrier)
}
