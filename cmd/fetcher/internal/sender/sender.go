package sender

import (
	"context"

	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/otel/propagation"

	"github.com/top-coins/cmd/fetcher/internal/config"
	"github.com/top-coins/cmd/fetcher/internal/sender/kafka"
	"github.com/top-coins/cmd/fetcher/internal/sender/local"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

type CoinInfoSender interface {
	Publish(ctx context.Context, coinsInfo []models.CoinInfo) error
	Close() error
}

func NewInfoSender(
	conf *config.FetcherConfig,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	tr *ctrace.CustomTracer,
) (CoinInfoSender, error) {
	const fnName = "new info sender"

	var cis CoinInfoSender

	switch conf.Sender {
	case config.ApacheKafka:
		sender, err := newKafkaSender(&conf.Kafka, prop, log, tr)
		if err != nil {
			return nil, errors.Wrap(err, fnName)
		}

		cis = sender
	default:
		cis = newLocalSender(log, tr)
	}

	log.Debug("Info sender created", clog.Attr("func", fnName), clog.Attr("sender", conf.Sender))

	return cis, nil
}

func newKafkaSender(
	cfg *config.KafkaProducer,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	tr *ctrace.CustomTracer,
) (*kafka.KafkaProducer, error) {
	const fnName = "new kafka sender"

	producer, err := kafka.NewKafkaProducer(cfg, prop, log, tr)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	return producer, nil
}

func newLocalSender(log *clog.CustomLogger, tr *ctrace.CustomTracer) *local.StdoutProducer {
	return local.NewStdoutProducer(log, tr)
}
