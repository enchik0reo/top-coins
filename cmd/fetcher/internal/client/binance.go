package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
	"github.com/top-coins/pkg/retry"
)

const binanceURL = "https://api.binance.com/api/v3/ticker/price?symbol=BTCUSDT" // {"symbol":"BTCUSDT","price":"79900.01000000"}

type binanceCoinInfo struct {
	CoinName string `json:"symbol"`
	PriceStr string `json:"price"`
}

type BinanceClient struct {
	*CoinsClient

	name clientName
	url  string
}

func newBinanceClient(cl *CoinsClient) *BinanceClient {
	bc := BinanceClient{
		CoinsClient: cl,
		name:        binance,
		url:         binanceURL,
	}

	return &bc
}

func (c *BinanceClient) ResourceName() string {
	return string(c.name)
}

func (c *BinanceClient) FetchInfo(ctx context.Context) (models.CoinInfo, error) {
	const fnName = "binance client: fetch info"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	body, err := c.doRequestWithRetry(ctx, req, retry.GetDefaultOptions())
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	info := binanceCoinInfo{}
	if err := json.Unmarshal(body, &info); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	coinInfo, err := c.mapCoin(info)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	c.log.DebugContext(ctx,
		"Coin info fetched",
		clog.Attr("func", fnName),
		clog.Attr("source", models.Binance),
		clog.Attr("price", coinInfo.Price),
	)

	return coinInfo, nil
}

func (c *BinanceClient) mapCoin(info binanceCoinInfo) (models.CoinInfo, error) {
	const fnName = "map coin"

	f, err := strconv.ParseFloat(info.PriceStr, 64)
	if err != nil {
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	cents := uint64(f * 100)

	return models.CoinInfo{
		Name:     models.BitCoin,
		Price:    cents,
		Currency: models.CentsUSD,
		Source:   models.Binance,
	}, nil
}
