package config

import (
	"time"

	"github.com/cockroachdb/errors"
	"github.com/ilyakaznacheev/cleanenv"
	"gopkg.in/yaml.v3"

	"github.com/top-coins/pkg/models"
)

type SenderType string

const (
	ApacheKafka SenderType = "kafka"
	LocalStdout SenderType = "local"
)

type MetricsServer struct {
	Address     string        `env:"METRICS_ADDRESS" env-default:"localhost:9090" env-required:"true"`
	Timeout     time.Duration `env:"METRICS_SERVER_TIMEOUT" env-default:"5s"`
	IdleTimeout time.Duration `env:"METRICS_SERVER_IDLE_TIMEOUT" env-default:"90s"`
}

type KafkaProducer struct {
	KafkaBrokers   []string      `env:"KAFKA_BROKERS" env-required:"true" env-default:"localhost:9092" env-separator:","`
	KafkaInfoTopic string        `env:"KAFKA_INFO_TOPIC" env-required:"true"`
	SourceName     string        `env:"SERVICE_NAME" env-default:"fetcher"`
	Timeot         time.Duration `env:"KAFKA_TIMEOUT" env-default:"10s"`
}

type HttpClient struct {
	Timeout time.Duration `env:"HTTP_TIMEOUT" env-default:"5s"`
}

type OtelCollector struct {
	Address string `env:"OTEL_COLLECTOR_ADDRESS" env-required:"true"`
}

type FetcherConfig struct {
	ServiceName   models.ServiceName
	Client        HttpClient
	Kafka         KafkaProducer
	OtelCollector OtelCollector
	Sender        SenderType `env:"FETCHER_SENDER" env-default:"local"`
	Metrics       MetricsServer

	Env         models.Environment `env:"ENVIRONMENT" env-default:"local"`
	FetchTicker time.Duration      `env:"FETCH_TICKER" env-default:"60s"`
	CtxTimeout  time.Duration      `env:"CTX_TIMEOUT" env-default:"10s"`
}

func NewConfigFromEnv() (*FetcherConfig, error) {
	const fnName = "new config from env"

	cfg := FetcherConfig{}

	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, errors.Wrap(err, fnName)
	}

	cfg.ServiceName = models.Fetcher

	return &cfg, nil
}

func (c *FetcherConfig) PrettyStr() (string, error) {
	const fnName = "fetcher config: pretty str"

	b, err := yaml.Marshal(c)
	if err != nil {
		return "", errors.Wrap(err, fnName)
	}

	return string(b), nil
}
