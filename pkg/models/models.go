package models

import (
	"errors"
)

var ErrNotFound = errors.New("not found")

type Environment string

const (
	Dev   Environment = "dev"
	Debug Environment = "debug"
	Local Environment = "local"
)

type ServiceName string

const (
	Fetcher   ServiceName = "fetcher"
	Gateway   ServiceName = "gateway"
	Processor ServiceName = "processor"
)
