package service

import (
	"context"
	"sync"
	"time"
	"uuid"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/cmd/fetcher/internal/contract"
	"github.com/top-coins/cmd/fetcher/internal/metrics"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/cmetrics"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

type CoinInfoCollector struct {
	tickTimeout time.Duration
	fetchers    []contract.CoinInfoFetcher

	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewCoinInfoCollector(
	ticker time.Duration,
	fetchers []contract.CoinInfoFetcher,
	log *clog.CustomLogger,
	tr *ctrace.CustomTracer,
) *CoinInfoCollector {
	return &CoinInfoCollector{
		tickTimeout: ticker,
		fetchers:    fetchers,

		log:    log,
		tracer: tr,
	}
}

func (c *CoinInfoCollector) StartCollect(ctx context.Context) chan []models.CoinInfo {
	const fnName = "coin info collector: start"

	ticker := time.NewTicker(c.tickTimeout)

	infoChan := make(chan []models.CoinInfo)

	c.log.Debug("Coin info collection loop started", clog.Attr("func", fnName))

	go func() {
		defer close(infoChan)
		defer ticker.Stop()
		defer c.log.Debug("Coin info collector stopped", clog.Attr("func", fnName))

		c.collectAndSend(ctx, infoChan)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.collectAndSend(ctx, infoChan)
			}
		}
	}()

	return infoChan
}

func (c *CoinInfoCollector) collectAndSend(ctx context.Context, infoChan chan []models.CoinInfo) {
	const fnName = "coin info collector: collect and send"

	ctx, span := c.tracer.StartNewRootSpan(ctx, fnName)
	defer span.End()

	resInfo, err := c.getCoinInfo(ctx)
	if err != nil {
		ctrace.FailSpan(span, err)
		c.log.ErrorContext(ctx, "Failed to get coin info", clog.Attr("error", err), clog.Attr("func", fnName))
	}

	select {
	case <-ctx.Done():
		return
	case infoChan <- resInfo:
		if err == nil {
			c.log.DebugContext(ctx, "Coin info batch collected", clog.Attr("func", fnName), clog.Attr("count", len(resInfo)))
		}
	}
}

func (c *CoinInfoCollector) getCoinInfo(ctx context.Context) ([]models.CoinInfo, error) {
	const fnName = "get coin info"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	ctx, cancel := context.WithTimeout(ctx, c.tickTimeout/2)
	defer cancel()

	resInfo := make([]models.CoinInfo, 0, len(c.fetchers))
	infoCh := make(chan models.CoinInfo, 1)
	wg := sync.WaitGroup{}

	var err error
	mu := sync.Mutex{}
	requestTime := time.Now().UTC()
	requestID := uuid.New().String()

	for _, fetcher := range c.fetchers {
		wg.Go(func() {
			const gfnName = "fetch info"

			ctx, gorutSpan := c.tracer.StartNewSpan(ctx, gfnName)
			defer gorutSpan.End()

			sourceName := fetcher.ResourceName()

			info, fetchErr := cmetrics.DurationWithReturn(metrics.ClientDuration, func() (models.CoinInfo, error) {
				return fetcher.FetchInfo(ctx)
			}, sourceName)
			cmetrics.IncResult(metrics.ClientRequestsTotal, fetchErr, sourceName)
			if fetchErr != nil {
				ctrace.FailSpan(gorutSpan, fetchErr)

				mu.Lock()
				err = errors.Join(err, fetchErr)
				mu.Unlock()

				return
			}

			info.RequestID = requestID
			info.RequestTime = requestTime

			infoCh <- info
		})
	}

	go func() {
		wg.Wait()
		close(infoCh)
	}()

	for info := range infoCh {
		resInfo = append(resInfo, info)
	}

	if len(resInfo) == 0 {
		err = errors.Wrap(err, fnName)
		ctrace.FailSpan(stepSpan, err)

		return nil, err
	}

	return resInfo, nil
}
