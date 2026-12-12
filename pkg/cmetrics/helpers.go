package cmetrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	statusOK    = "ok"
	statusError = "error"
)

type OperationWithReturn[T any] func() (T, error)

type Operation func() error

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
