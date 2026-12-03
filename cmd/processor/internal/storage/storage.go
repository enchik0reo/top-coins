package storage

import (
	"context"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

type database interface {
	GetCoinLastInfo(ctx context.Context, name string) (models.CoinInfo, error)
	GetCoinHistory(ctx context.Context, name string, sinceTime time.Time) ([]models.CoinInfo, error)
	SaveCoinInfo(ctx context.Context, coinsInfo []models.CoinInfo) error
}

type cache interface {
	SetValue(ctx context.Context, key string, value any) error
	GetCoinInfo(ctx context.Context, key string) (models.CoinInfo, error)
}

type StorageService struct {
	database database
	cache    cache

	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewStorageService(database database, cache cache, log *clog.CustomLogger, t *ctrace.CustomTracer) *StorageService {
	return &StorageService{
		database: database,
		cache:    cache,

		log:    log,
		tracer: t,
	}
}

func (s *StorageService) GetCoinLastInfo(ctx context.Context, coinName string) (models.CoinInfo, error) {
	const fnName = "storage service: get coin last info"

	ctx, stepSpan := s.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	coin, err := s.cache.GetCoinInfo(ctx, coinName)
	if err == nil {
		s.log.DebugContext(ctx, "Coin last info loaded from cache", clog.Attr("func", fnName), clog.Attr("key", coinName))

		return coin, nil
	}
	if errors.Is(err, models.ErrNotFound) {
		s.log.DebugContext(ctx, "Key doesn't exist in cache", clog.Attr("key", coinName), clog.Attr("func", fnName))
	} else {
		s.log.ErrorContext(ctx, "Can't get key in cache", clog.Attr("key", coinName), clog.Attr("func", fnName))
	}

	coin, err = s.database.GetCoinLastInfo(ctx, coinName)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	s.log.DebugContext(ctx, "Coin last info loaded from database", clog.Attr("func", fnName), clog.Attr("name", coinName))

	// go func() {}()  --- Асинхронно записать в кэш

	return coin, nil
}

func (s *StorageService) GetCoinHistory(ctx context.Context, coinName string, sinceTime time.Time) ([]models.CoinInfo, error) {
	const fnName = "storage service: get coin history"

	ctx, stepSpan := s.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	history, err := s.database.GetCoinHistory(ctx, coinName, sinceTime)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return nil, errors.Wrap(err, fnName)
	}

	s.log.DebugContext(ctx,
		"Coin history loaded",
		clog.Attr("func", fnName),
		clog.Attr("name", coinName),
		clog.Attr("count", len(history)),
	)

	return history, nil
}

func (s *StorageService) SaveCoinInfo(ctx context.Context, coinName string, coinsInfo []models.CoinInfo) error {
	const fnName = "storage service: save coin info"

	ctx, stepSpan := s.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	if err := s.database.SaveCoinInfo(ctx, coinsInfo); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	coin, err := s.database.GetCoinLastInfo(ctx, coinName)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	if err := s.cache.SetValue(ctx, coinName, coin); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	s.log.DebugContext(ctx,
		"Coin info saved to database and cache",
		clog.Attr("func", fnName),
		clog.Attr("name", coinName),
		clog.Attr("count", len(coinsInfo)),
	)

	return nil
}
