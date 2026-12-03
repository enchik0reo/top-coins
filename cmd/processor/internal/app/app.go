package app

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/top-coins/cmd/processor/internal/config"
	"github.com/top-coins/cmd/processor/internal/kafka"
	"github.com/top-coins/cmd/processor/internal/processor"
	grpcsrv "github.com/top-coins/cmd/processor/internal/server/grpc"
	"github.com/top-coins/cmd/processor/internal/storage"
	"github.com/top-coins/cmd/processor/internal/storage/cache"
	"github.com/top-coins/cmd/processor/internal/storage/db"
	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
	"github.com/top-coins/pkg/telemetry"
)

type App struct {
	cfg *config.ProcessorConfig

	db         *db.PSQLDatabase
	cache      *cache.RedisCache
	storageSvc *storage.StorageService
	kafkaSvc   *kafka.KafkaService
	gRPCSrv    *grpcsrv.GRPCServer
	processor  *processor.ProcessorService

	log                *clog.CustomLogger
	tracer             *ctrace.CustomTracer
	telemetryProviders *telemetry.Providers
}

func New() *App {
	const fnName = "new processor app"

	cfg, err := config.NewConfigFromEnv()
	if err != nil {
		log.Fatalf("Can't create config from env, func: %s\n", fnName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.CtxTimeout)
	defer cancel()

	tProviders, err := telemetry.InitProviders(ctx, cfg.ServiceName, cfg.OtelCollector.Address)
	if err != nil {
		log.Fatalf("can't init telemetry provider, func: %s\n", fnName)
	}

	appLogger := clog.NewCustomLogger(cfg.ServiceName, cfg.Env, clog.WithTelemetryProvider(tProviders.LogProvider))
	appTracer := ctrace.NewCustomTracer(cfg.ServiceName, tProviders.TraceProvider)

	app := &App{
		cfg:                cfg,
		log:                appLogger,
		tracer:             appTracer,
		telemetryProviders: tProviders,
	}

	cfgStr, err := app.cfg.PrettyStr()
	if err != nil {
		app.log.Error("Can't create pretty config", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}
	app.log.Info("Config loaded", clog.Attr("func", fnName), clog.Attr("config", cfgStr))

	app.db = db.NewDatabase(&cfg.Postgres, app.log, app.tracer)
	app.cache = cache.NewCache(cfg.Redis, app.log, app.tracer)
	app.storageSvc = storage.NewStorageService(app.db, app.cache, app.log, app.tracer)
	kService, err := kafka.NewKafkaService(&cfg.Kafka, app.telemetryProviders.Propagator, app.log, app.tracer)
	if err != nil {
		app.log.Error("Can't create new kafka service", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}

	app.kafkaSvc = kService
	app.processor = processor.NewProcessorService(
		app.storageSvc,
		app.storageSvc,
		app.kafkaSvc.Producer,
		app.kafkaSvc.Consumer,
		app.log, app.tracer,
	)

	gRPCsrv, err := grpcsrv.NewServer(cfg, app.storageSvc, app.telemetryProviders.Propagator, app.log, app.tracer)
	if err != nil {
		app.log.Error("Can't create new grpc server", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}

	app.gRPCSrv = gRPCsrv

	return app
}

func (a *App) MustRun() {
	const fnName = "processor app: must run"

	a.log.Info("Processor app is running")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := a.db.Connect(ctx, a.cfg.CtxTimeout); err != nil {
		a.log.Error("Can't connect to db", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}
	a.log.Debug("Database client connected succesfully", clog.Attr("func ", fnName))

	if err := a.cache.CheckConnection(ctx, a.cfg.CtxTimeout); err != nil {
		a.log.Error("Can't check cache client connection", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}
	a.log.Debug("Cache connection checked succesfully", clog.Attr("func ", fnName))

	if err := a.processor.Run(ctx); err != nil {
		a.log.Error("Can't run processor", clog.Attr("error", err), clog.Attr("func", fnName))
		os.Exit(1)
	}
	a.log.Debug("Processor service started succesfully", clog.Attr("func", fnName))

	go func() {
		if err := a.gRPCSrv.Run(); err != nil {
			a.log.Error("Can't run grpc server", clog.Attr("error", err), clog.Attr("func", fnName))
			os.Exit(1)
		}
	}()
	a.log.Debug("Server gRPC started successfully", clog.Attr("func ", fnName))

	a.log.Info("Processor app started successfully")

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGTERM, syscall.SIGINT)
	<-stopCh
	cancel()

	a.mustStop()
}

func (a *App) mustStop() {
	const fnName = "must stop"

	a.log.Info("Processor app is stopping")

	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.CtxTimeout)
	defer cancel()

	if err := a.gRPCSrv.Stop(ctx); err != nil {
		a.log.Error("Can't stop grpc server", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("gRPC server stopped", clog.Attr("func", fnName))
	}

	a.processor.Stop()
	a.log.Debug("Processor service stopped", clog.Attr("func", fnName))

	if err := a.kafkaSvc.Consumer.Close(); err != nil {
		a.log.Error("Can't close kafka consumer", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("Kafka consumer closed", clog.Attr("func", fnName))
	}

	if err := a.kafkaSvc.Producer.Close(); err != nil {
		a.log.Error("Can't close kafka producer", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("Kafka producer closed", clog.Attr("func", fnName))
	}

	if err := a.cache.Close(); err != nil {
		a.log.Error("Can't close cache", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("Cache client closed", clog.Attr("func", fnName))
	}

	if err := a.db.Close(); err != nil {
		a.log.Error("Can't close db", clog.Attr("error", err), clog.Attr("func", fnName))
	} else {
		a.log.Debug("Database client closed", clog.Attr("func", fnName))
	}

	if err := a.telemetryProviders.Shutdown(ctx); err != nil {
		a.log.Warn("Fail to stop telemerty providers", clog.Attr("func", fnName))
	}

	a.log.Info("Processor app stopped gracefully")
}
