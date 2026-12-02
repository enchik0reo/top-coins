package local

import (
	"context"
	"fmt"
	"os"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

type StdoutProducer struct {
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewStdoutProducer(log *clog.CustomLogger, t *ctrace.CustomTracer) *StdoutProducer {
	return &StdoutProducer{
		log:    log,
		tracer: t,
	}
}

func (p *StdoutProducer) Publish(ctx context.Context, coinsInfo []models.CoinInfo) error {
	const fnName = "stdout producer: publish"

	ctx, stepSpan := p.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	if _, err := fmt.Fprintf(os.Stdout, "Coins:\n%+v\n", coinsInfo); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	p.log.DebugContext(ctx, "Coin info published to stdout", clog.Attr("func", fnName), clog.Attr("count", len(coinsInfo)))

	return nil
}

func (p *StdoutProducer) Close() error {
	return nil
}
