package app

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/top-coins/cmd/fetcher/internal/client"
	"github.com/top-coins/cmd/fetcher/internal/config"
	"github.com/top-coins/cmd/fetcher/internal/sender"
	"github.com/top-coins/cmd/fetcher/internal/service"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/cmetrics"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/models"
	"github.com/top-coins/pkg/telemetry"
)

type coinInfoCollector interface {
	StartCollect(ctx context.Context) chan []models.CoinInfo
}

type coinInfoSender interface {
	Publish(ctx context.Context, coinsInfo []models.CoinInfo) error
	Close() error
}

type App struct {
	cfg *config.FetcherConfig
	wg  sync.WaitGroup

	infoCollector coinInfoCollector
	infoSender    coinInfoSender

	log                *clog.CustomLogger
	tracer             *ctrace.CustomTracer
	telemetryProviders *telemetry.Providers
	metricsSrv         *cmetrics.Server
}

func New() *App {
	const fnName = "new fethcer app"

	cfg, err := config.NewConfigFromEnv()
	if err != nil {
		log.Fatalf("Can't create config from env, func: %s\n", fnName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.CtxTimeout)
	defer cancel()

	tProviders, err := telemetry.InitProviders(ctx, cfg.ServiceName, cfg.OtelCollector.Address)
	if err != nil {
		log.Fatalf("Can't init telemetry providers, func: %s\n", fnName)
	}

	appLogger := clog.NewCustomLogger(cfg.ServiceName, cfg.Env, clog.WithTelemetryProvider(tProviders.LogProvider))
	appTracer := ctrace.NewCustomTracer(cfg.ServiceName, tProviders.TraceProvider)
	appMetricsSrv := cmetrics.NewServer(cfg.Metrics.Address, cfg.Metrics.Timeout, cfg.Metrics.IdleTimeout)

	app := &App{
		cfg:                cfg,
		log:                appLogger,
		tracer:             appTracer,
		telemetryProviders: tProviders,
		metricsSrv:         appMetricsSrv,
	}

	cfgStr, err := app.cfg.PrettyStr()
	if err != nil {
		app.log.Error("Can't create pretty config", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}
	app.log.Info("Config loaded", clog.Attr("func", fnName), clog.Attr("config", cfgStr))

	fetchers := client.NewCoinsClient(app.cfg.Client.Timeout, app.log, app.tracer).BringFetchers()
	app.infoCollector = service.NewCoinInfoCollector(app.cfg.FetchTicker, fetchers, app.log, app.tracer)

	infoSender, err := sender.NewInfoSender(app.cfg, app.telemetryProviders.Propagator, app.log, app.tracer)
	if err != nil {
		app.log.Error("Can't create info sender", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}

	app.infoSender = infoSender

	return app
}

func (a *App) MustRun() {
	const fnName = "fetcher app: must run"

	a.log.Info("Fetcher service is running", "env", a.cfg.Env)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		if err := a.metricsSrv.Start(); err != nil {
			a.log.Error("Failed over working metrics sever", clog.Attr("error", err), clog.Attr("func", fnName))
			os.Exit(1)
		}
	}()
	a.log.Debug("Metrics server started successfully", clog.Attr("func", fnName))

	infoCh := a.infoCollector.StartCollect(ctx)
	a.log.Debug("Coin info collector started successfully", clog.Attr("func", fnName))

	a.wg.Go(func() {
		const goFnName = "fetcher app: process coin info"

		for coinsInfo := range infoCh {
			pubCtx, span := a.tracer.StartNewRootSpan(ctx, goFnName)

			if err := a.infoSender.Publish(pubCtx, coinsInfo); err != nil {
				ctrace.FailSpan(span, err)
				a.log.ErrorContext(pubCtx, "Can't publish info", clog.Attr("error", err), clog.Attr("func", goFnName))
			}

			span.End()
		}
	})

	a.log.Debug("Coin info sender started successfully", clog.Attr("func", fnName))
	a.log.Info("Fetcher service started successfully")

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)
	<-stopCh
	cancel()

	a.mustStop()
}

func (a *App) mustStop() {
	const fnName = "fetcher app: must stop"

	a.log.Info("Fetcher service is finishing")

	a.wg.Wait()

	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.CtxTimeout)
	defer cancel()

	if err := a.infoSender.Close(); err != nil {
		a.log.Warn("Fail to close info sender", clog.Attr("error", err), clog.Attr("func", fnName))
	}

	if err := a.telemetryProviders.Shutdown(ctx); err != nil {
		a.log.Warn("Fail to stop telemerty providers", clog.Attr("func", fnName))
	}

	if err := a.metricsSrv.Stop(ctx); err != nil {
		a.log.Warn("Fail to stop metrics server", clog.Attr("func", fnName))
	}

	a.log.Info("Fetcher stopped gracefully")
}
