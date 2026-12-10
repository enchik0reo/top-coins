package contract

import (
	"context"

	"github.com/top-coins/pkg/models"
)

type CoinInfoFetcher interface {
	ResourceName() string
	FetchInfo(ctx context.Context) (models.CoinInfo, error)
}
