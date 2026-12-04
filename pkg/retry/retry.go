package retry

import (
	"context"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/cockroachdb/errors"

	"github.com/top-coins/pkg/clog"
)

const (
	defaultRetries             = uint(5)
	defaultInitialDelay        = time.Second
	defaultMaxDelay            = time.Second
	defaultMultiplier          = float64(2.0)
	defaultRandomizationFactor = float64(0.0)
	defaultMaxElapsedTime      = time.Duration(0)
)

type OperationWithReturn[T any] func() (T, error)

type Operation func() error

type Options struct {
	Retries             uint
	InititalDelay       time.Duration
	MaxDelay            time.Duration
	RandomizationFactor float64
	Multiplier          float64
	MaxElapsedTime      time.Duration
}

var ErrRetriesExceeded = errors.New("backoff retries exceeded")

var defaultOpts = &Options{
	Retries:             defaultRetries,
	InititalDelay:       defaultInitialDelay,
	MaxDelay:            defaultMaxDelay,
	Multiplier:          defaultMultiplier,
	RandomizationFactor: defaultRandomizationFactor,
	MaxElapsedTime:      defaultMaxElapsedTime,
}

func DoWithReturn[T any](
	ctx context.Context,
	op OperationWithReturn[T],
	log *clog.CustomLogger,
	fnNameParent string,
	opts *Options,
) (T, error) {
	const fnName = "retry: do with return"

	if opts == nil {
		opts = defaultOpts
	}

	res, err := backoff.Retry(
		ctx,
		backoff.Operation[T](op),
		backoff.WithBackOff(getBackOff(opts)),
		backoff.WithMaxTries(opts.Retries),
		backoff.WithNotify(func(err error, d time.Duration) {
			log.InfoContext(ctx, "Start retry",
				clog.Attr("cause", err),
				clog.Attr("prev_duration", d.String()),
				clog.Attr("source_fn_name", fnNameParent),
				clog.Attr("current_fn_name", fnName))
		}),
		backoff.WithMaxElapsedTime(opts.MaxElapsedTime),
	)

	if err == nil {
		return res, nil
	}

	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return res, errors.Wrap(err, fnName)
	}

	var permanent *backoff.PermanentError
	if errors.As(err, &permanent) {
		return res, permanent.Unwrap()
	}

	return res, errors.Wrap(errors.Wrap(ErrRetriesExceeded, err.Error()), fnName)
}

func Do(
	ctx context.Context,
	op Operation,
	log *clog.CustomLogger,
	fnNameParent string,
	opts *Options,
) error {
	const fnName = "retry: do"

	if opts == nil {
		opts = defaultOpts
	}

	_, err := backoff.Retry(
		ctx,
		func() (error, error) {
			return nil, op()
		},
		backoff.WithBackOff(getBackOff(opts)),
		backoff.WithMaxTries(opts.Retries),
		backoff.WithNotify(func(err error, d time.Duration) {
			log.InfoContext(ctx, "Start retry",
				clog.Attr("cause", err),
				clog.Attr("prev_duration", d.String()),
				clog.Attr("source_fn_name", fnNameParent),
				clog.Attr("current_fn_name", fnName))
		}),
		backoff.WithMaxElapsedTime(opts.MaxElapsedTime),
	)

	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return errors.Wrap(err, fnName)
	}

	var permanent *backoff.PermanentError
	if errors.As(err, &permanent) {
		return permanent.Unwrap()
	}

	return errors.Wrap(errors.Wrap(ErrRetriesExceeded, err.Error()), fnName)
}

func getBackOff(opts *Options) *backoff.ExponentialBackOff {
	return &backoff.ExponentialBackOff{
		InitialInterval:     opts.InititalDelay,
		MaxInterval:         opts.MaxDelay,
		Multiplier:          opts.Multiplier,
		RandomizationFactor: opts.RandomizationFactor,
	}
}

func UnrecoverableError(err error) error {
	return backoff.Permanent(err)
}

func GetDefaultOptions() *Options {
	opts := *defaultOpts
	return &opts
}
