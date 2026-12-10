package metrics

import (
	"context"
	"net/http"

	"github.com/cockroachdb/errors"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/top-coins/cmd/fetcher/internal/config"
	"github.com/top-coins/pkg/clog"
)

type MetricsServer struct {
	httpSrv *http.Server

	log *clog.CustomLogger
}

func NewServer(cfg *config.MetricsServer, l *clog.CustomLogger) *MetricsServer {
	mux := chi.NewMux()
	mux.Handle("/metrics", promhttp.Handler())

	srv := &http.Server{
		Addr:         cfg.Address,
		Handler:      mux,
		ReadTimeout:  cfg.Timeout,
		WriteTimeout: cfg.Timeout,
		IdleTimeout:  cfg.IdleTimeout,
	}
	return &MetricsServer{
		httpSrv: srv,

		log: l,
	}
}

func (s *MetricsServer) Start() error {
	const fnName = "metrics server: start"

	s.log.Debug("Metrics server is listening", clog.Attr("func", fnName), clog.Attr("addr", s.httpSrv.Addr))

	err := s.httpSrv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Wrap(err, fnName)
	}

	return nil
}

func (s *MetricsServer) Stop(ctx context.Context) error {
	const fnName = "metrics server: stop"

	if err := s.httpSrv.Shutdown(ctx); err != nil {
		return errors.Wrap(err, fnName)
	}

	return nil
}
