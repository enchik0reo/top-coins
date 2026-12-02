package handler

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

var ErrInvalidCoinName = errors.New("invalid coin name")

func (cr *CustomRouter) getCoinLastInfo() http.HandlerFunc {
	const fnName = "custom router: get last coin info"

	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		parentSpan := ctrace.SpanFromCtx(ctx)
		ctx, stepSpan := cr.tracer.StartNewSpan(ctx, fnName)
		defer stepSpan.End()

		defer func() {
			if err := r.Body.Close(); err != nil {
				cr.log.ErrorContext(ctx, "Can't close body", clog.Attr("error", err), clog.Attr("func", fnName))
			}
		}()

		rawCoinName := r.URL.Query().Get("name")
		cr.log.DebugContext(ctx, "Last coin info requested", clog.Attr("func", fnName), clog.Attr("name", rawCoinName))

		ctx, cancel := context.WithTimeout(ctx, cr.timeout)
		defer cancel()

		parsedCoinName, err := parseCoinName(rawCoinName)
		if err != nil {
			ctrace.FailSpan(parentSpan, err)
			ctrace.FailSpan(stepSpan, err)

			cr.log.ErrorContext(ctx, "Can't parse coin name", clog.Attr("error", err), clog.Attr("func", fnName), clog.Attr("coin_name", rawCoinName))

			cr.mustSendResponseJSON(ctx, w,
				http.StatusBadRequest,
				map[string]any{"error": http.StatusText(http.StatusBadRequest)},
			)

			return
		}

		coin, err := cr.coinClient.CoinLastInfo(ctx, string(parsedCoinName))
		if err != nil {
			ctrace.FailSpan(parentSpan, err)
			ctrace.FailSpan(stepSpan, err)

			cr.log.ErrorContext(ctx, "Can't get last coin info", clog.Attr("error", err), clog.Attr("func", fnName), clog.Attr("coin_name", rawCoinName))

			cr.mustSendResponseJSON(ctx, w,
				http.StatusInternalServerError,
				map[string]any{"error": http.StatusText(http.StatusInternalServerError)},
			)

			return
		}

		cr.log.DebugContext(ctx, "Last coin info sent", clog.Attr("func", fnName), clog.Attr("name", parsedCoinName))

		cr.mustSendResponseJSON(ctx, w,
			http.StatusOK,
			map[string]any{"coin": coin},
		)
	}
}

func (cr *CustomRouter) getCoinHistory() http.HandlerFunc {
	const fnName = "custom router: get coin history"

	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		parentSpan := ctrace.SpanFromCtx(ctx)
		ctx, stepSpan := cr.tracer.StartNewSpan(ctx, fnName)
		defer stepSpan.End()

		defer func() {
			if err := r.Body.Close(); err != nil {
				cr.log.ErrorContext(ctx, "Can't close body", clog.Attr("error", err), clog.Attr("func", fnName))
			}
		}()

		rawCoinName := r.URL.Query().Get("name")
		rawSinceTime := r.URL.Query().Get("since")
		cr.log.DebugContext(ctx, "Coin history requested", clog.Attr("func", fnName), clog.Attr("name", rawCoinName), clog.Attr("since", rawSinceTime))

		ctx, cancel := context.WithTimeout(ctx, cr.timeout)
		defer cancel()

		parsedCoinName, err := parseCoinName(rawCoinName)
		if err != nil {
			ctrace.FailSpan(parentSpan, err)
			ctrace.FailSpan(stepSpan, err)

			cr.log.ErrorContext(ctx, "Can't parse coin name", clog.Attr("error", err), clog.Attr("func", fnName), clog.Attr("coin_name", rawCoinName))

			cr.mustSendResponseJSON(ctx, w,
				http.StatusBadRequest,
				map[string]any{"error": http.StatusText(http.StatusBadRequest)},
			)

			return
		}

		parcedSinceTime, err := parseSinceTime(rawSinceTime)
		if err != nil {
			ctrace.FailSpan(parentSpan, err)
			ctrace.FailSpan(stepSpan, err)

			cr.log.ErrorContext(ctx, "Can't parse since time", clog.Attr("error", err), clog.Attr("func", fnName), clog.Attr("since_time", rawSinceTime))

			cr.mustSendResponseJSON(ctx, w,
				http.StatusBadRequest,
				map[string]any{"error": http.StatusText(http.StatusBadRequest)},
			)

			return
		}

		coins, err := cr.coinClient.CoinHistory(ctx, string(parsedCoinName), parcedSinceTime)
		if err != nil {
			ctrace.FailSpan(parentSpan, err)
			ctrace.FailSpan(stepSpan, err)

			cr.log.ErrorContext(ctx, "Can't get coin history", clog.Attr("error", err), clog.Attr("func", fnName), clog.Attr("coin_name", rawCoinName))

			cr.mustSendResponseJSON(ctx, w,
				http.StatusInternalServerError,
				map[string]any{"error": http.StatusText(http.StatusInternalServerError)},
			)

			return
		}

		cr.log.DebugContext(ctx, "Coin history sent", clog.Attr("func", fnName), clog.Attr("name", parsedCoinName), clog.Attr("count", len(coins)))

		cr.mustSendResponseJSON(ctx, w,
			http.StatusOK,
			map[string]any{"coins_history": coins},
		)
	}
}

func parseCoinName(rawName string) (models.CoinName, error) {
	const fnName = "parse coin name"

	normalized := models.CoinName(strings.ToUpper(strings.TrimSpace(rawName)))
	if !normalized.IsValid() {
		return "", errors.Wrap(ErrInvalidCoinName, fnName)
	}
	return normalized, nil
}

func parseSinceTime(strTime string) (time.Time, error) {
	const fnName = "parse since time"

	sinceTimestamp, err := strconv.Atoi(strTime)
	if err != nil {
		return time.Time{}, errors.Wrap(err, fnName)
	}

	sinceDate := time.Unix(int64(sinceTimestamp), 0)

	return sinceDate, nil
}
