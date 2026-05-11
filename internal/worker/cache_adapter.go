package worker

import (
	"context"
	"time"

	"github.com/thebolarin/webhook-go/internal/cache"
)

type RealCache struct {
	maxEndpointFailures int64
}

func NewRealCache(max int64) *RealCache {
	return &RealCache{maxEndpointFailures: max}
}

func (c *RealCache) IsEndpointBlocked(ctx context.Context, endpoint string, max int64) (bool, error) {
	return cache.IsEndpointBlocked(ctx, endpoint, max)
}

func (c *RealCache) EnqueueRetry(ctx context.Context, payload string, retryAt time.Time) error {
	return cache.EnqueueRetry(ctx, payload, retryAt)
}

func (c *RealCache) IncrementEndpointFailure(ctx context.Context, endpoint string) (int64, error) {
	return cache.IncrementEndpointFailure(ctx, endpoint)
}

func (c *RealCache) PushToDLQ(ctx context.Context, payload string) error {
	return cache.PushToDLQ(ctx, payload)
}

func (c *RealCache) Dequeue(ctx context.Context) (string, error) {
	return cache.Dequeue(ctx)
}

func (c *RealCache) Enqueue(ctx context.Context, payload string) error {
	return cache.Enqueue(ctx, payload)
}

func (c *RealCache) DequeueDueRetries(ctx context.Context) ([]string, error) {
	return cache.DequeueDueRetries(ctx)
}