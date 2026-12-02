package kafka

import (
	"github.com/cockroachdb/errors"

	"github.com/top-coins/cmd/processor/internal/config"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
)

type KafkaService struct {
	cfg    *config.Kafka
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer

	Consumer *KafkaConsumer
	Producer *KafkaProducer
}

func NewKafkaService(cfg *config.Kafka, log *clog.CustomLogger, t *ctrace.CustomTracer) (*KafkaService, error) {
	const fnName = "new kafka Service"

	producer, err := newKafkaProducer(cfg, log, t)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	return &KafkaService{
		Consumer: newKafkaConsumer(cfg, log, t),
		Producer: producer,
		cfg:      cfg,
		log:      log,
		tracer:   t,
	}, nil
}
