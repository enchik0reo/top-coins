package cache

import (
	"context"
	"encoding/json"

	"github.com/cockroachdb/errors"
	"github.com/redis/go-redis/v9"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

func (c *RedisCache) SetValue(ctx context.Context, key string, value any) error {
	const fnName = "redis cache: set key val"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	bytes, err := json.Marshal(value)
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	if err := c.client.Set(ctx, key, bytes, 0).Err(); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return errors.Wrap(err, fnName)
	}

	c.log.DebugContext(ctx, "Value saved to cache", clog.Attr("func", fnName), clog.Attr("key", key))

	return nil
}

func (c *RedisCache) GetCoinInfo(ctx context.Context, key string) (models.CoinInfo, error) {
	const fnName = "redis cache: get value"

	ctx, stepSpan := c.tracer.StartNewSpan(ctx, fnName)
	defer stepSpan.End()

	bytes, err := c.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		c.log.InfoContext(ctx, "Key doesn't exists", clog.Attr("key", key), clog.Attr("func", fnName))

		return models.CoinInfo{}, errors.Wrap(models.ErrNotFound, fnName)
	}
	if err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	res := models.CoinInfo{}

	if err := json.Unmarshal(bytes, &res); err != nil {
		ctrace.FailSpan(stepSpan, err)
		return models.CoinInfo{}, errors.Wrap(err, fnName)
	}

	c.log.DebugContext(ctx, "Value loaded from cache", clog.Attr("func", fnName), clog.Attr("key", key))

	return res, nil
}
