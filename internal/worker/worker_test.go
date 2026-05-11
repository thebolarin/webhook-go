package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/thebolarin/webhook-go/internal/model"
)

func newTestPool(cache CacheClient, repo RepositoryClient, delivery DeliveryClient) *Pool {
	return &Pool{
		workers:             1,
		maxRetryDelay:       60,
		maxEndpointFailures: 5,
		cache:               cache,
		repo:                repo,
		delivery:            delivery,
	}
}

func TestProcess_SuccessfulDelivery(t *testing.T) {
	mockCache := &MockCache{}
	mockRepo := &MockRepository{}
	mockDelivery := &MockDelivery{}

	job := Job{WebhookID: 1, URL: "https://example.com", Payload: "{}", Attempt: 0}

	mockCache.On("IsEndpointBlocked", mock.Anything, job.URL, int64(5)).Return(false, nil)
	mockDelivery.On("Deliver", job.URL, job.Payload).Return(nil)
	mockRepo.On("UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusSuccessful, 1, mock.Anything, mock.Anything).Return(nil)

	pool := newTestPool(mockCache, mockRepo, mockDelivery)
	pool.process(context.Background(), 1, job)

	mockDelivery.AssertCalled(t, "Deliver", job.URL, job.Payload)
	mockRepo.AssertCalled(t, "UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusSuccessful, 1, mock.Anything, mock.Anything)
}

func TestProcess_FailedDelivery_SchedulesRetry(t *testing.T) {
	mockCache := &MockCache{}
	mockRepo := &MockRepository{}
	mockDelivery := &MockDelivery{}

	job := Job{WebhookID: 2, URL: "https://example.com", Payload: "{}", Attempt: 0}

	mockCache.On("IsEndpointBlocked", mock.Anything, job.URL, int64(5)).Return(false, nil)
	mockDelivery.On("Deliver", job.URL, job.Payload).Return(errors.New("connection refused"))
	mockCache.On("EnqueueRetry", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockRepo.On("UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusPending, 1, mock.Anything, mock.Anything).Return(nil)

	pool := newTestPool(mockCache, mockRepo, mockDelivery)
	pool.process(context.Background(), 1, job)

	mockCache.AssertCalled(t, "EnqueueRetry", mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertCalled(t, "UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusPending, 1, mock.Anything, mock.Anything)
}

func TestProcess_ExceedsMaxDelay_GoesToDLQ(t *testing.T) {
	mockCache := &MockCache{}
	mockRepo := &MockRepository{}
	mockDelivery := &MockDelivery{}

	job := Job{WebhookID: 3, URL: "https://example.com", Payload: "{}", Attempt: 6}

	mockCache.On("IsEndpointBlocked", mock.Anything, job.URL, int64(5)).Return(false, nil)
	mockDelivery.On("Deliver", job.URL, job.Payload).Return(errors.New("connection refused"))
	mockCache.On("IncrementEndpointFailure", mock.Anything, job.URL).Return(int64(1), nil)
	mockCache.On("PushToDLQ", mock.Anything, mock.Anything).Return(nil)
	mockRepo.On("UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusFailed, 7, mock.Anything, mock.Anything).Return(nil)

	pool := newTestPool(mockCache, mockRepo, mockDelivery)
	pool.process(context.Background(), 1, job)

	mockCache.AssertCalled(t, "PushToDLQ", mock.Anything, mock.Anything)
	mockCache.AssertCalled(t, "IncrementEndpointFailure", mock.Anything, job.URL)
	mockRepo.AssertCalled(t, "UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusFailed, 7, mock.Anything, mock.Anything)
}

func TestProcess_BlockedEndpoint_SkipsDelivery(t *testing.T) {
	mockCache := &MockCache{}
	mockRepo := &MockRepository{}
	mockDelivery := &MockDelivery{}

	job := Job{WebhookID: 4, URL: "https://bad-endpoint.com", Payload: "{}", Attempt: 0}

	mockCache.On("IsEndpointBlocked", mock.Anything, job.URL, int64(5)).Return(true, nil)
	mockRepo.On("UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusFailed, 0, mock.Anything, mock.Anything).Return(nil)

	pool := newTestPool(mockCache, mockRepo, mockDelivery)
	pool.process(context.Background(), 1, job)

	mockDelivery.AssertNotCalled(t, "Deliver", mock.Anything, mock.Anything)
	mockRepo.AssertCalled(t, "UpdateWebhookStatus", mock.Anything, job.WebhookID, model.StatusFailed, 0, mock.Anything, mock.Anything)
}

func TestCalculateBackoff(t *testing.T) {
	tests := []struct {
		attempt  int
		expected float64
		exceedsMax bool
	}{
		{attempt: 0, expected: 1, exceedsMax: false},
		{attempt: 1, expected: 2, exceedsMax: false},
		{attempt: 2, expected: 4, exceedsMax: false},
		{attempt: 3, expected: 8, exceedsMax: false},
		{attempt: 4, expected: 16, exceedsMax: false},
		{attempt: 5, expected: 32, exceedsMax: false},
		{attempt: 6, expected: 64, exceedsMax: true},
	}

	maxDelay := 60.0
	for _, tt := range tests {
		result := calculateBackoff(tt.attempt)
		assert.Equal(t, tt.expected, result, "attempt %d backoff should be %f", tt.attempt, tt.expected)
		assert.Equal(t, tt.exceedsMax, result > maxDelay, "attempt %d exceeds max delay check failed", tt.attempt)
	}
}