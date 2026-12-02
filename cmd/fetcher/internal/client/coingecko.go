package client

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

const (
	coingeckoURL = "https://api.coingecko.com/api/v3/simple/price?ids=bitcoin&vs_currencies=usd" // {"bitcoin":{"usd":79782}}
	usd          = "usd"
)

type coingeckoCoinInfo struct {
	BTCData map[string]uint64 `json:"bitcoin"`
}

type CoingeckoClient struct {
	*CoinsClient
	url string
}

func newCoingeckoClient(cl *CoinsClient) *CoingeckoClient {
	bc := CoingeckoClient{
		CoinsClient: cl,
		url:         coingeckoURL,
	}

	return &bc
}

func (c *CoingeckoClient) FetchInfo(ctx context.Context) (models.CoinInfo, error) {
	const fnName = "Coingecko client: fetch info"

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

	info := coingeckoCoinInfo{}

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
		clog.Attr("source", models.Coingecko),
		clog.Attr("price", coinInfo.Price),
	)

	return coinInfo, nil
}

func (c *CoingeckoClient) mapCoin(info coingeckoCoinInfo) (models.CoinInfo, error) {
	const fnName = "map coin"

	btcPrice, ok := info.BTCData[usd]
	if !ok {
		return models.CoinInfo{}, errors.Wrap(ErrorEmptyPrice, fnName)
	}

	cents := uint64(btcPrice * 100)

	return models.CoinInfo{
		Name:     models.BitCoin,
		Price:    cents,
		Currency: models.CentsUSD,
		Source:   models.Coingecko,
	}, nil
}
