package processor

import (
	"context"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/cmd/processor/internal/kafka"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

type saver interface {
	SaveCoinInfo(ctx context.Context, coinName string, coinsInfo []models.CoinInfo) error
}

type getter interface {
	GetCoinLastInfo(ctx context.Context, coinName string) (models.CoinInfo, error)
	GetCoinHistory(ctx context.Context, coinName string, sinceTime time.Time) ([]models.CoinInfo, error)
}

type publisher interface {
	Publish(ctx context.Context, coinInfo models.CoinInfo) error
}

type consumer interface {
	StartConsume(ctx context.Context) (<-chan *kafka.CoinMessage, error)
}

type ProcessorService struct {
	saver     saver
	getter    getter
	publisher publisher
	consumer  consumer

	stopCh chan struct{}

	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewProcessorService(svr saver, gtr getter, pbl publisher, cnsm consumer, log *clog.CustomLogger, t *ctrace.CustomTracer) *ProcessorService {
	stopCh := make(chan struct{}, 1)

	return &ProcessorService{
		saver:     svr,
		getter:    gtr,
		publisher: pbl,
		consumer:  cnsm,

		stopCh: stopCh,

		log:    log,
		tracer: t,
	}
}

func (p *ProcessorService) Run(ctx context.Context) error {
	const fnName = "processor service: Run"

	msgCh, err := p.consumer.StartConsume(ctx)
	if err != nil {
		return errors.Wrap(err, fnName)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				p.log.Debug("Context canceled", clog.Attr("func", fnName))
				return
			case <-p.stopCh:
				p.log.Debug("Service stopped gracefully", clog.Attr("func", fnName))
				return
			case msg := <-msgCh:
				if err := p.processMessage(msg.Context(), msg); err != nil {
					p.log.Error("Can't process message", clog.Attr("error", err), clog.Attr("func", fnName))
				}
			}
		}
	}()

	return nil
}

func (p *ProcessorService) Stop() {
	close(p.stopCh)
}

func (p *ProcessorService) processMessage(ctx context.Context, msg *kafka.CoinMessage) error {
	const fnName = "process message"

	ctx, stepSpan := p.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	info := msg.GetCoinInfo()
	p.log.DebugContext(ctx, "Coin message received", clog.Attr("func", fnName), clog.Attr("coins", len(info)))

	defer func() {
		if err := msg.Commit(ctx); err != nil {
			p.log.Error("Can't commit message", clog.Attr("error", err), clog.Attr("func", fnName))
			return
		}

		p.log.Debug("Kafka message committed", clog.Attr("func", fnName))
	}()

	if err := msg.GetError(); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	durHour := time.Now().Add(-time.Hour)
	hourHistory, err := p.getter.GetCoinHistory(ctx, string(info[0].Name), durHour)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	if err := p.saver.SaveCoinInfo(ctx, string(info[0].Name), info); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	p.log.DebugContext(ctx, "Coin message processed", clog.Attr("func", fnName), clog.Attr("coins", len(info)))

	go p.notifyIfIncrease(ctx, info, hourHistory)

	return nil
}

func (p *ProcessorService) notifyIfIncrease(ctx context.Context, currentCoinInfo, hourHistory []models.CoinInfo) {
	const fnName = "notify if increase"

	ctx, stepSpan := p.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	currCoinPrice := coinAvgPrice(currentCoinInfo)
	historyPrice := coinAvgPrice(hourHistory)

	if currCoinPrice > historyPrice {

		coin, err := p.getter.GetCoinLastInfo(ctx, string(currentCoinInfo[0].Name))
		if err != nil {
			ctrace.FailSpan(stepSpan, err)
			p.log.ErrorContext(ctx, "Can't get coin last info", clog.Attr("error", err), clog.Attr("func", fnName))

			return
		}

		if err := p.publisher.Publish(ctx, coin); err != nil {
			ctrace.FailSpan(stepSpan, err)
			p.log.ErrorContext(ctx, "Can't publish coin info", clog.Attr("error", err), clog.Attr("func", fnName))

			return
		}

		p.log.DebugContext(ctx, "Price increase alert published", clog.Attr("func", fnName), clog.Attr("coin", coin.Name))
	}
}

func coinAvgPrice(coins []models.CoinInfo) uint64 {
	if len(coins) == 0 {
		return 0
	}

	var tempSum uint64
	var currCoinAvg uint64

	for _, coin := range coins {
		tempSum += coin.Price
	}

	currCoinAvg = tempSum / uint64(len(coins))

	return currCoinAvg
}
