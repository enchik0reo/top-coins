package cmetrics

import (
	"context"
	"net/http"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Server struct {
	httpSrv *http.Server
}

type ServerCfg struct {
	Address     string
	Timeout     time.Duration
	IdleTimeout time.Duration
}

func NewServer(address string, timeout, idleTimeout time.Duration) *Server {
	mux := chi.NewMux()
	mux.Handle("/metrics", promhttp.Handler())

	srv := &http.Server{
		Addr:         address,
		Handler:      mux,
		ReadTimeout:  timeout,
		WriteTimeout: timeout,
		IdleTimeout:  idleTimeout,
	}
	return &Server{
		httpSrv: srv,
	}
}

func (s *Server) Start() error {
	const fnName = "metrics server: start"

	err := s.httpSrv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Wrap(err, fnName)
	}

	return nil
}

func (s *Server) Stop(ctx context.Context) error {
	const fnName = "metrics server: stop"

	if err := s.httpSrv.Shutdown(ctx); err != nil {
		return errors.Wrap(err, fnName)
	}

	return nil
}
