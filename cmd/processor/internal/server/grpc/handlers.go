package grpcsrv

import (
	"context"

	"github.com/cockroachdb/errors"
	"google.golang.org/protobuf/types/known/timestamppb"

	protov1 "github.com/top-coins/pkg/api/proto/v1"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
)

func (s *GRPCServer) GetCoinLastInfo(ctx context.Context, req *protov1.GetCoinLastInfoRequest) (*protov1.GetCoinLastInfoResponse, error) {
	const fnName = "grpc server: get coin info"

	ctx, stepSpan := s.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	coin, err := s.storage.GetCoinLastInfo(ctx, req.GetName())
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	pCoin := protov1.Coin{
		Id:          coin.ID,
		RequestId:   coin.RequestID,
		Name:        string(coin.Name),
		Price:       coin.Price,
		Currency:    string(coin.Currency),
		Source:      string(coin.Source),
		RequestTime: timestamppb.New(coin.RequestTime),
	}

	s.log.DebugContext(ctx,
		"Coin info request handled",
		clog.Attr("func", fnName),
		clog.Attr("name", req.GetName()),
	)

	return &protov1.GetCoinLastInfoResponse{
		Coin: &pCoin,
	}, nil
}

func (s *GRPCServer) GetCoinHistory(ctx context.Context, req *protov1.GetCoinHistoryRequest) (*protov1.GetCoinHistoryResponse, error) {
	const fnName = "grpc server: get coin history"

	ctx, stepSpan := s.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	history, err := s.storage.GetCoinHistory(ctx, req.GetName(), req.GetSinceTime().AsTime())
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	pHistory := make([]*protov1.Coin, 0, len(history))

	for _, coin := range history {
		pHistory = append(pHistory, &protov1.Coin{
			Id:          coin.ID,
			RequestId:   coin.RequestID,
			Name:        string(coin.Name),
			Price:       coin.Price,
			Currency:    string(coin.Currency),
			Source:      string(coin.Source),
			RequestTime: timestamppb.New(coin.RequestTime),
		})
	}

	s.log.DebugContext(ctx,
		"Coin history request handled",
		clog.Attr("func", fnName),
		clog.Attr("name", req.GetName()),
		clog.Attr("count", len(pHistory)),
	)

	return &protov1.GetCoinHistoryResponse{
		History: pHistory,
	}, nil
}
