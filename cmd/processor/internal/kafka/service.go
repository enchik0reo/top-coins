package kafka

import (
	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/otel/propagation"

	"github.com/top-coins/cmd/processor/internal/config"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
)

type KafkaService struct {
	Consumer *KafkaConsumer
	Producer *KafkaProducer

	cfg    *config.Kafka
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewKafkaService(
	cfg *config.Kafka,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	t *ctrace.CustomTracer,
) (*KafkaService, error) {
	const fnName = "new kafka Service"

	producer, err := newKafkaProducer(cfg, prop, log, t)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	return &KafkaService{
		Consumer: newKafkaConsumer(cfg, prop, log, t),
		Producer: producer,

		cfg:    cfg,
		log:    log,
		tracer: t,
	}, nil
}
