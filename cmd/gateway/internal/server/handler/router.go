package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"

	"github.com/top-coins/cmd/gateway/internal/config"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
)

type coinClient interface {
	CoinLastInfo(ctx context.Context, name string) (models.CoinInfo, error)
	CoinHistory(ctx context.Context, name string, since time.Time) ([]models.CoinInfo, error)
}

type CustomRouter struct {
	*chi.Mux

	coinClient coinClient
	timeout    time.Duration

	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer
}

func NewCustomRouter(c coinClient, cfg config.ApiServer, log *clog.CustomLogger, t *ctrace.CustomTracer) http.Handler {
	r := &CustomRouter{
		Mux:        chi.NewRouter(),
		coinClient: c,
		timeout:    cfg.Timeout,
		log:        log,
		tracer:     t,
	}

	r.Mux.Use(middleware.RequestID)
	r.Mux.Use(middleware.Recoverer)
	r.Mux.Use(middleware.URLFormat)
	r.Mux.Use(middleware.RealIP)
	r.Mux.Use(traceMw(t))
	r.Mux.Use(loggerMw(log))
	r.Mux.Use(corsSettingsMw(cfg.AllowDomains))

	r.Get("/api/v1/newest_info", r.getCoinLastInfo())
	r.Get("/api/v1/history", r.getCoinHistory())

	return r
}
