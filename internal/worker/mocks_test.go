package worker

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/thebolarin/webhook-go/internal/model"
)

type MockCache struct {
	mock.Mock
}

func (m *MockCache) IsEndpointBlocked(ctx context.Context, endpoint string, max int64) (bool, error) {
	args := m.Called(ctx, endpoint, max)
	return args.Bool(0), args.Error(1)
}

func (m *MockCache) EnqueueRetry(ctx context.Context, payload string, retryAt time.Time) error {
	args := m.Called(ctx, payload, retryAt)
	return args.Error(0)
}

func (m *MockCache) IncrementEndpointFailure(ctx context.Context, endpoint string) (int64, error) {
	args := m.Called(ctx, endpoint)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockCache) PushToDLQ(ctx context.Context, payload string) error {
	args := m.Called(ctx, payload)
	return args.Error(0)
}

func (m *MockCache) Dequeue(ctx context.Context) (string, error) {
	args := m.Called(ctx)
	return args.String(0), args.Error(1)
}

func (m *MockCache) Enqueue(ctx context.Context, payload string) error {
	args := m.Called(ctx, payload)
	return args.Error(0)
}

func (m *MockCache) DequeueDueRetries(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	return args.Get(0).([]string), args.Error(1)
}

type MockRepository struct {
	mock.Mock
}

func (m *MockRepository) UpdateWebhookStatus(ctx context.Context, id int, status model.WebhookStatus, retries int, lastAttemptAt *time.Time, nextRetryAt *time.Time) error {
	args := m.Called(ctx, id, status, retries, lastAttemptAt, nextRetryAt)
	return args.Error(0)
}

type MockDelivery struct {
	mock.Mock
}

func (m *MockDelivery) Deliver(url string, payload string) error {
	args := m.Called(url, payload)
	return args.Error(0)
}