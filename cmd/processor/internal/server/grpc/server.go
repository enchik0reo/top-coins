package grpcsrv

import (
	"context"
	"net"
	"time"

	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"

	"github.com/top-coins/cmd/processor/internal/config"
	protov1 "github.com/top-coins/pkg/api/proto/v1"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

var _ protov1.CoinInfoServiceServer = (*GRPCServer)(nil)

type storage interface {
	GetCoinLastInfo(ctx context.Context, name string) (models.CoinInfo, error)
	GetCoinHistory(ctx context.Context, name string, sinceTime time.Time) ([]models.CoinInfo, error)
}

type GRPCServer struct {
	protov1.UnimplementedCoinInfoServiceServer

	storage  storage
	server   *grpc.Server
	listener net.Listener

	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewServer(
	cfg *config.ProcessorConfig,
	stor storage,
	prop propagation.TextMapPropagator,
	log *clog.CustomLogger,
	t *ctrace.CustomTracer,
) (*GRPCServer, error) {
	const fnName = "new server"

	lis, err := net.Listen("tcp", cfg.Server.Address)
	if err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	srv := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler(otelgrpc.WithPropagators(prop))),
	)

	coinSrv := &GRPCServer{
		storage:  stor,
		server:   srv,
		listener: lis,

		log:    log,
		tracer: t,
	}

	protov1.RegisterCoinInfoServiceServer(srv, coinSrv)

	return coinSrv, nil
}

func (s *GRPCServer) Run() error {
	const fnName = "grpc server: run"

	err := s.server.Serve(s.listener)
	if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return errors.Wrap(err, fnName)
	}

	return nil
}

func (s *GRPCServer) Stop(ctx context.Context) error {
	const fnName = "grpc server: stop"

	if s.server == nil && s.listener == nil {
		return nil
	}

	var err error

	if s.server != nil {
		doneCh := make(chan struct{})

		go func() {
			s.server.GracefulStop()
			close(doneCh)
		}()

		select {
		case <-ctx.Done():
			err = errors.Join(err, ctx.Err())
			s.server.Stop()
		case <-doneCh:
		}
	}

	if s.listener != nil {
		errLis := s.listener.Close()
		if errLis != nil {
			err = errors.Join(err, errLis)
		}
	}

	return errors.Wrap(err, fnName)
}
