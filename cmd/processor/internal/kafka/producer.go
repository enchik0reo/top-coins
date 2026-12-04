package kafka

import (
	"context"
	"encoding/json"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/propagation"

	"github.com/top-coins/cmd/processor/internal/config"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

var ErrEmptyBrokers = errors.New("empty brokers list")

type KafkaProducer struct {
	writer *kafka.Writer
	prop   propagation.TextMapPropagator

	cfg    *config.Kafka
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func newKafkaProducer(
	cfg *config.Kafka,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	trace *ctrace.CustomTracer,
) (*KafkaProducer, error) {
	const fnName = "new kafka producer"

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeot)
	defer cancel()

	if len(cfg.Brokers) == 0 {
		return nil, errors.Wrap(ErrEmptyBrokers, fnName)
	}

	brokerAddr := cfg.Brokers[0]
	conn, err := kafka.DialContext(ctx, "tcp", brokerAddr)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}
	if err := conn.Close(); err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	w := &kafka.Writer{
		Addr:                   kafka.TCP(cfg.Brokers...),
		Topic:                  cfg.CoinAlertTopic,
		Balancer:               &kafka.LeastBytes{},
		AllowAutoTopicCreation: true,
		MaxAttempts:            10,
	}

	return &KafkaProducer{
		writer: w,
		prop:   prop,

		cfg:    cfg,
		log:    log,
		tracer: trace,
	}, nil
}

func (p *KafkaProducer) Publish(ctx context.Context, coinInfo models.CoinInfo) error {
	const fnName = "kafka producer: publish"

	ctx, stepSpan := p.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	ctx, cancel := context.WithTimeout(ctx, p.cfg.Timeot)
	defer cancel()

	keyBytes := []byte(coinInfo.Name)

	valueBytes, err := json.Marshal(coinInfo)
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

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	p.log.DebugContext(ctx,
		"Alert published to kafka",
		clog.Attr("func", fnName),
		clog.Attr("coin", coinInfo.Name),
		clog.Attr("topic", p.cfg.CoinAlertTopic),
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
