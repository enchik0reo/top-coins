package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	statusOK    = "ok"
	statusError = "error"
)

type OperationWithReturn[T any] func() (T, error)

type Operation func() error

var (
	ClientDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fetcher_client_duration_seconds",
			Help:    "Duration of client calls per source in seconds.",
			Buckets: []float64{0.05, 0.1, 0.15, 0.2, 0.25, 0.35, 0.5, 1, 2},
		},
		[]string{"source"},
	)
	ClientRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fetcher_client_requests_total",
			Help: "Total number of client attempts per source and status.",
		},
		[]string{"source", "status"},
	)

	KafkaProduceDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fetcher_kafka_produce_duration_seconds",
			Help:    "Duration of producing messages to Kafka per topic in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		},
		[]string{"topic"},
	)
	KafkaProduceTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fetcher_kafka_produce_total",
			Help: "Total number of Kafka produce attempts per topic and status.",
		},
		[]string{"topic", "status"},
	)
)

func DurationWithReturn[T any](hv *prometheus.HistogramVec, op OperationWithReturn[T], lvs ...string) (T, error) {
	start := time.Now()
	res, err := op()
	hv.WithLabelValues(lvs...).Observe(time.Since(start).Seconds())

	return res, err
}

func Duration(hv *prometheus.HistogramVec, op Operation, lvs ...string) error {
	start := time.Now()
	err := op()
	hv.WithLabelValues(lvs...).Observe(time.Since(start).Seconds())

	return err
}

func IncResult(cv *prometheus.CounterVec, err error, lvs ...string) {
	status := statusOK
	if err != nil {
		status = statusError
	}

	allLables := make([]string, 0, len(lvs)+1)
	allLables = append(allLables, lvs...)
	allLables = append(allLables, status)

	cv.WithLabelValues(allLables...).Inc()
}
