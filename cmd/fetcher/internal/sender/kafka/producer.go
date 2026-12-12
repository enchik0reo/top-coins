package kafka

import (
	"context"
	"encoding/json"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/propagation"

	"github.com/top-coins/cmd/fetcher/internal/config"
	"github.com/top-coins/cmd/fetcher/internal/metrics"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/cmetrics"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

var ErrEmptyBrokers = errors.New("empty brokers list")

type KafkaProducer struct {
	writer *kafka.Writer
	prop   propagation.TextMapPropagator

	cfg    *config.KafkaProducer
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewKafkaProducer(
	cfg *config.KafkaProducer,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	tr *ctrace.CustomTracer,
) (*KafkaProducer, error) {
	const fnName = "new kafka producer"

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeot)
	defer cancel()

	if len(cfg.KafkaBrokers) == 0 {
		return nil, errors.Wrap(ErrEmptyBrokers, fnName)
	}

	brokerAddr := cfg.KafkaBrokers[0]
	conn, err := kafka.DialContext(ctx, "tcp", brokerAddr)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}
	if err := conn.Close(); err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	w := &kafka.Writer{
		Addr:                   kafka.TCP(cfg.KafkaBrokers...),
		Topic:                  cfg.KafkaInfoTopic,
		Balancer:               &kafka.LeastBytes{},
		AllowAutoTopicCreation: true,
		MaxAttempts:            20,
	}

	return &KafkaProducer{
		writer: w,
		prop:   prop,

		cfg:    cfg,
		log:    log,
		tracer: tr,
	}, nil
}

func (p *KafkaProducer) Publish(ctx context.Context, coinsInfo []models.CoinInfo) error {
	const fnName = "kafka producer: publish"

	ctx, cancel := context.WithTimeout(ctx, p.cfg.Timeot)
	defer cancel()

	ctx, stepSpan := p.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	keyBytes := []byte(coinsInfo[0].Name)

	valueBytes, err := json.Marshal(coinsInfo)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)

		return errors.Wrap(err, fnName)
	}

	headers := models.InjectTraceContextInKafkaHeaders(ctx, p.prop,
		[]kafka.Header{
			{Key: "source", Value: []byte(p.cfg.SourceName)},
			{Key: "content-type", Value: []byte("application/json")},
		})

	message := kafka.Message{
		Key:     keyBytes,
		Value:   valueBytes,
		Headers: headers,
		Time:    time.Now(),
	}

	err = cmetrics.Duration(metrics.KafkaProduceDuration, func() error {
		return p.writer.WriteMessages(ctx, message)
	}, p.cfg.KafkaInfoTopic)
	cmetrics.IncResult(metrics.KafkaProduceTotal, err, p.cfg.KafkaInfoTopic)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)

		return errors.Wrap(err, fnName)
	}

	p.log.DebugContext(ctx,
		"Coin info published to kafka",
		clog.Attr("func", fnName),
		clog.Attr("count", len(coinsInfo)),
		clog.Attr("topic", p.cfg.KafkaInfoTopic),
	)

	return nil
}

func (p *KafkaProducer) Close() error {
	const fnName = "kafka producer: close"

	if err := p.writer.Close(); err != nil {
		return errors.Wrap(err, fnName)
	}

	return nil
}
