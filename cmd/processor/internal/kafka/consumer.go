package kafka

import (
	"context"
	"encoding/json"

	"github.com/cockroachdb/errors"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/propagation"

	"github.com/top-coins/cmd/processor/internal/config"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

var ErrEmptyInfo = errors.New("empty information field")

type KafkaConsumer struct {
	reader *kafka.Reader
	prop   propagation.TextMapPropagator

	cfg    *config.Kafka
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func newKafkaConsumer(
	cfg *config.Kafka,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	t *ctrace.CustomTracer,
) *KafkaConsumer {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        cfg.Brokers,
		Topic:          cfg.CoinInfoTopic,
		GroupID:        cfg.ConsumerGroupID,
		MinBytes:       10e3,
		MaxBytes:       10e6,
		MaxWait:        cfg.Timeot,
		CommitInterval: 0,
		StartOffset:    kafka.LastOffset,
	})

	return &KafkaConsumer{
		reader: r,
		prop:   prop,
		cfg:    cfg,
		log:    log,
		tracer: t,
	}
}

func (c *KafkaConsumer) StartConsume(ctx context.Context) (<-chan *CoinMessage, error) {
	const fnName = "kafka consumer: consume"

	outChan := make(chan *CoinMessage, 100)

	c.log.DebugContext(ctx, "Kafka consumer started", clog.Attr("func", fnName), clog.Attr("topic", c.cfg.CoinInfoTopic))

	go func() {
		defer close(outChan)

		for {
			select {
			case <-ctx.Done():
				c.log.DebugContext(ctx, "Kafka consumer stopped", clog.Attr("func", fnName))
				return
			default:
				if err := c.processMessage(ctx, outChan); err != nil {
					c.log.Error("Can't process message", clog.Attr("error", err), clog.Attr("func", fnName))
				}
			}
		}
	}()

	return outChan, nil
}

func (c *KafkaConsumer) processMessage(ctx context.Context, outChan chan *CoinMessage) error {
	const fnName = "process message"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	msg, err := c.reader.FetchMessage(ctx)
	if errors.Is(err, context.Canceled) {
		c.log.DebugContext(ctx, "Kafka consumer stopped", clog.Attr("func", fnName))
		return nil
	}
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		c.log.ErrorContext(ctx, "Can't fetch kafka message", clog.Attr("error", err), clog.Attr("func", fnName))
		return errors.Wrap(err, fnName)
	}

	coinMsg := c.mustReadMessage(ctx, msg)

	select {
	case <-ctx.Done():
		c.log.DebugContext(ctx, "Kafka consumer stopped", clog.Attr("func", fnName))
	case outChan <- coinMsg:
		c.log.DebugContext(ctx,
			"Coins info sended",
			clog.Attr("func", fnName),
			clog.Attr("coins_count", len(coinMsg.info)),
		)
	}

	return nil
}

func (c *KafkaConsumer) mustReadMessage(baseCtx context.Context, msg kafka.Message) *CoinMessage {
	const fnName = "must read message "

	parentCtx := models.ExtractTraceContextFromKafkaHeaders(baseCtx, c.prop, msg.Headers)
	ctx, stepSpan := c.tracer.StartNewSpan(parentCtx, fnName)
	defer stepSpan.End()

	var commitFn = func(cCtx context.Context) error {
		return c.reader.CommitMessages(cCtx, msg)
	}
	var coinsInfo []models.CoinInfo
	if err := json.Unmarshal(msg.Value, &coinsInfo); err != nil {
		c.log.ErrorContext(ctx, "Can't unmarshal kafka message value", clog.Attr("error", err), clog.Attr("func", fnName))
		ctrace.FailSpan(stepSpan, err)

		return &CoinMessage{
			ctx:        ctx,
			info:       coinsInfo,
			err:        err,
			commitFunc: commitFn,
		}
	}

	c.log.DebugContext(ctx,
		"Kafka message decoded",
		clog.Attr("func", fnName),
		clog.Attr("coins_count", len(coinsInfo)),
		clog.Attr("offset", msg.Offset),
	)

	if len(coinsInfo) == 0 {
		return &CoinMessage{
			ctx:        ctx,
			info:       coinsInfo,
			err:        ErrEmptyInfo,
			commitFunc: commitFn,
		}
	}

	return &CoinMessage{
		ctx:        ctx,
		info:       coinsInfo,
		commitFunc: commitFn,
	}
}

func (c *KafkaConsumer) Close() error {
	const fnName = "kafka consumer: close"

	if err := c.reader.Close(); err != nil {
		return errors.Wrap(err, fnName)
	}

	return nil
}
