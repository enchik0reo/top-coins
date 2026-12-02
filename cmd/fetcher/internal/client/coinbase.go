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
)

const (
	coinbaseURL = "https://api.coinbase.com/v2/prices/BTC-USD/spot" // {"data":{"amount":"79744.025","base":"BTC","currency":"USD"}}
	price       = "amount"
)

type coinbaseCoinInfo struct {
	Data map[string]string `json:"data"`
}

type CoinbaseClient struct {
	*CoinsClient
	url string
}

func newCoinbaseClient(cl *CoinsClient) *CoinbaseClient {
	bc := CoinbaseClient{
		CoinsClient: cl,
		url:         coinbaseURL,
	}

	return &bc
}

func (c *CoinbaseClient) FetchInfo(ctx context.Context) (models.CoinInfo, error) {
	const fnName = "coinbase client: fetch info"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			c.log.ErrorContext(ctx, "Fail to close response body", clog.Attr("error", err), clog.Attr("func", fnName))
		}
	}()

	if resp.StatusCode != http.StatusOK {
		err = errors.Wrap(ErrorStatusCode, fnName)
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, err
	}

	info := coinbaseCoinInfo{}

	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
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
		clog.Attr("source", models.Coinbase),
		clog.Attr("price", coinInfo.Price),
	)

	return coinInfo, nil
}

func (c *CoinbaseClient) mapCoin(info coinbaseCoinInfo) (models.CoinInfo, error) {
	const fnName = "map coin"

	btcPriceStr, ok := info.Data[price]
	if !ok {
		return models.CoinInfo{}, errors.Wrap(ErrorEmptyPrice, fnName)
	}

	f, err := strconv.ParseFloat(btcPriceStr, 64)
	if err != nil {
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	cents := uint64(f * 100)

	return models.CoinInfo{
		Name:     models.BitCoin,
		Price:    cents,
		Currency: models.CentsUSD,
		Source:   models.Coinbase,
	}, nil
}
