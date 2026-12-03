package app

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	grpcclient "github.com/top-coins/cmd/gateway/internal/client/grpc"
	"github.com/top-coins/cmd/gateway/internal/config"
	"github.com/top-coins/cmd/gateway/internal/server"
	"github.com/top-coins/cmd/gateway/internal/server/handler"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/telemetry"
)

type App struct {
	cfg    config.GatewayConfig
	log    *clog.CustomLogger
	tracer *ctrace.CustomTracer

	client             *grpcclient.Client
	httpServer         *server.Server
	telemetryProviders *telemetry.Providers
}

func New() *App {
	const fnName = "new gateway app"

	cfg, err := config.NewConfigFromEnv()
	if err != nil {
		log.Fatalf("Can't create config from env, func: %s\n", fnName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.CtxTimeout)
	defer cancel()

	tProviders, err := telemetry.InitProviders(ctx, cfg.ServiceName, cfg.OtelCollector.Address)
	if err != nil {
		log.Fatalf("can't init telemetry providers, func: %s\n", fnName)
	}

	appLogger := clog.NewCustomLogger(cfg.ServiceName, cfg.Env, clog.WithTelemetryProvider(tProviders.LogProvider))
	appTracer := ctrace.NewCustomTracer(cfg.ServiceName, tProviders.TraceProvider)

	app := &App{
		cfg:    cfg,
		log:    appLogger,
		tracer: appTracer,

		telemetryProviders: tProviders,
	}

	cfgStr, err := app.cfg.PrettyStr()
	if err != nil {
		app.log.Error("Can't create pretty config", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}
	app.log.Info("Config loaded", clog.Attr("func", fnName), clog.Attr("config", cfgStr))

	client, err := grpcclient.NewClient(cfg.GRPCClient.Address, app.telemetryProviders.Propagator, app.log, app.tracer)
	if err != nil {
		app.log.Error("Can't create new client", clog.Attr("error", err))
		os.Exit(1)
	}

	app.client = client
	app.log.Debug("gRPC client created", clog.Attr("func", fnName))

	router := handler.NewCustomRouter(client, cfg.ApiServer, app.log, app.tracer)
	srv := server.New(router, &cfg.ApiServer, app.log)
	app.httpServer = srv

	return app
}

func (a *App) MustRun() {
	const fnName = "app: must run"

	a.log.Info("Gateway service is running", "env", a.cfg.Env)

	go func() {
		if err := a.httpServer.Start(); err != nil {
			a.log.Error("Failed over working api sever", clog.Attr("error", err), clog.Attr("func", fnName))
			os.Exit(1)
		}
	}()
	a.log.Debug("HTTP server started successfully", clog.Attr("func", fnName))

	a.log.Info("Gateway service started successfully")

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)
	<-stopCh

	a.mustStop()
}

func (a *App) mustStop() {
	const fnName = "app: must stop"

	a.log.Info("Gateway service is finishing")

	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.CtxTimeout)
	defer cancel()

	if err := a.httpServer.Stop(ctx); err != nil {
		a.log.Error("Failed to close server session", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("HTTP server stopped", clog.Attr("func", fnName))
	}

	if err := a.client.Close(); err != nil {
		a.log.Error("Failed to close client session", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("gRPC client closed", clog.Attr("func", fnName))
	}

	if err := a.telemetryProviders.Shutdown(ctx); err != nil {
		a.log.Warn("Fail to stop telemerty providers", clog.Attr("func", fnName))
	}

	a.log.Info("Gateway stopped gracefully")
}
