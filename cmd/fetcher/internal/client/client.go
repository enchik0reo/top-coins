package client

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/cmd/fetcher/internal/contract"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/retry"
)

type clientName string

const (
	binance   clientName = "binance"
	coinbase  clientName = "coinbase"
	coingecko clientName = "coingecko"
	kraken    clientName = "kraken"
)

var (
	ErrorStatusCode      = errors.New("unexpected response status code")
	ErrorEmptyPrice      = errors.New("empty price")
	ErrorWrongStatusCode = errors.New("wrong response status code")
)

type CoinsClient struct {
	httpClient http.Client
	timeout    time.Duration

	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewCoinsClient(tm time.Duration, log *clog.CustomLogger, tr *ctrace.CustomTracer) *CoinsClient {
	cc := CoinsClient{
		timeout: tm,
		log:     log,
		tracer:  tr,
	}

	cc.httpClient = http.Client{
		Transport: &http.Transport{
			MaxIdleConnsPerHost: 10,
			IdleConnTimeout:     5 * tm,
		},
		Timeout: tm,
	}

	return &cc
}

func (c *CoinsClient) BringFetchers() []contract.CoinInfoFetcher {
	return []contract.CoinInfoFetcher{
		newBinanceClient(c),
		newCoinbaseClient(c),
		newCoingeckoClient(c),
		newKrakenClient(c),
	}
}

func (c *CoinsClient) doRequestWithRetry(ctx context.Context, req *http.Request, opts *retry.Options) ([]byte, error) {
	const fnName = "do request with retry"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	body, err := retry.DoWithReturn(ctx, func() ([]byte, error) {
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, errors.Wrap(err, fnName)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				c.log.ErrorContext(ctx,
					"Fail to close response body",
					clog.Attr("error", err),
					clog.Attr("func", fnName),
				)

				ctrace.FailSpan(stepSpan, err)
			}
		}()

		if resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode >= http.StatusInternalServerError {
			return nil, errors.Wrap(ErrorWrongStatusCode, fnName)
		}
		if resp.StatusCode != http.StatusOK {
			c.log.ErrorContext(ctx,
				"Unexpected status code",
				clog.Attr("error", err),
				clog.Attr("status_code", resp.StatusCode),
				clog.Attr("func", fnName),
			)

			return nil, retry.UnrecoverableError(errors.Wrap(ErrorStatusCode, fnName))
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, retry.UnrecoverableError(errors.Wrap(err, fnName))
		}

		return body, nil
	}, c.log, fnName, opts)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	return body, nil
}
