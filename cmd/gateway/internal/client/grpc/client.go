package grpcclient

import (
	"context"
	"fmt"
	"time"

	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"

	protov1 "github.com/top-coins/pkg/api/proto/v1"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

var ErrEmptyResponce = fmt.Errorf("responce is empty")

type Client struct {
	conn       *grpc.ClientConn
	grpcClient protov1.CoinInfoServiceClient

	log   *clog.CustomLogger
	trace *ctrace.CustomTracer
}

func NewClient(
	addr string,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	tr *ctrace.CustomTracer,
) (*Client, error) {
	const fnName = "new client"

	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(otelgrpc.WithPropagators(prop))),
	)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	return &Client{
		conn:       conn,
		grpcClient: protov1.NewCoinInfoServiceClient(conn),

		log:   log,
		trace: tr,
	}, nil
}

func (c *Client) Close() error {
	const fnName = "client: close"

	if c.conn != nil {
		if err := c.conn.Close(); err != nil {
			return errors.Wrap(err, fnName)
		}
	}
	return nil
}

func (c *Client) CoinLastInfo(ctx context.Context, name string) (models.CoinInfo, error) {
	const fnName = "client: get last coin"

	ctx, stepSpan := c.trace.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	req := &protov1.GetCoinLastInfoRequest{
		Name: name,
	}

	resp, err := c.grpcClient.GetCoinLastInfo(ctx, req)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	pbCoin := resp.GetCoin()
	if pbCoin == nil {
		err = errors.Wrap(ErrEmptyResponce, fnName)
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, err
	}

	c.log.DebugContext(ctx, "Last coin info received", clog.Attr("func", fnName), clog.Attr("name", name))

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

	resp, err := c.grpcClient.GetCoinHistory(ctx, req)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	pbCoinHistory := resp.GetHistory()
	if pbCoinHistory == nil {
		err = errors.Wrap(ErrEmptyResponce, fnName)
		ctrace.FailSpan(stepSpan, err)
		return nil, err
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
