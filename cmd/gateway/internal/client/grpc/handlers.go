package grpcclient

import (
	"context"
	"time"

	"github.com/cockroachdb/errors"
	"google.golang.org/protobuf/types/known/timestamppb"

	protov1 "github.com/top-coins/pkg/api/proto/v1"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
	"github.com/top-coins/pkg/retry"
)

func (c *Client) CoinLastInfo(ctx context.Context, coinName string) (models.CoinInfo, error) {
	const fnName = "client: get last coin"

	ctx, stepSpan := c.trace.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	req := &protov1.GetCoinLastInfoRequest{
		Name: coinName,
	}

	resp, err := retry.DoWithReturn(ctx, func() (*protov1.GetCoinLastInfoResponse, error) {
		return c.grpcClient.GetCoinLastInfo(ctx, req)
	}, c.log, fnName, retry.GetDefaultOptions())
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	pbCoin := resp.GetCoin()
	if pbCoin == nil {
		err = errors.Wrap(ErrEmptyResponce, fnName)
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	c.log.DebugContext(ctx, "Last coin info received", clog.Attr("func", fnName), clog.Attr("name", coinName))

	return models.CoinInfo{
		ID:          pbCoin.GetId(),
		Name:        models.CoinName(pbCoin.GetName()),
		Price:       pbCoin.GetPrice(),
		Currency:    models.CoinCurrency(pbCoin.GetCurrency()),
		Source:      models.CoinSource(pbCoin.GetSource()),
		RequestTime: pbCoin.GetRequestTime().AsTime(),
	}, nil
}

func (c *Client) CoinHistory(ctx context.Context, name string, since time.Time) ([]models.CoinInfo, error) {
	const fnName = "client: coin history"

	ctx, stepSpan := c.trace.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	req := &protov1.GetCoinHistoryRequest{
		Name:      name,
		SinceTime: timestamppb.New(since),
	}

	resp, err := retry.DoWithReturn(ctx, func() (*protov1.GetCoinHistoryResponse, error) {
		return c.grpcClient.GetCoinHistory(ctx, req)
	}, c.log, fnName, retry.GetDefaultOptions())
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	pbCoinHistory := resp.GetHistory()
	if pbCoinHistory == nil {
		err = errors.Wrap(ErrEmptyResponce, fnName)
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	res := make([]models.CoinInfo, 0, len(pbCoinHistory))

	for _, pbCoin := range pbCoinHistory {
		res = append(res, models.CoinInfo{
			ID:          pbCoin.GetId(),
			RequestID:   pbCoin.GetRequestId(),
			Name:        models.CoinName(pbCoin.GetName()),
			Price:       pbCoin.GetPrice(),
			Currency:    models.CoinCurrency(pbCoin.GetCurrency()),
			Source:      models.CoinSource(pbCoin.GetSource()),
			RequestTime: pbCoin.GetRequestTime().AsTime(),
		})
	}

	c.log.DebugContext(ctx, "Coin history received", clog.Attr("func", fnName), clog.Attr("name", name), clog.Attr("count", len(res)))

	return res, nil
}
