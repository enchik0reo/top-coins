package grpcclient

import (
	"fmt"

	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	protov1 "github.com/top-coins/pkg/api/proto/v1"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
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
