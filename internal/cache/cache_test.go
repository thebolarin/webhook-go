package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/thebolarin/webhook-go/internal/cache"
)

type CacheTestSuite struct {
	suite.Suite
	container *redis.RedisContainer
	ctx       context.Context
}

func (s *CacheTestSuite) SetupSuite() {
	s.ctx = context.Background()

	container, err := redis.RunContainer(s.ctx,
		testcontainers.WithImage("redis:7"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("Ready to accept connections"),
		),
	)
	s.Require().NoError(err)
	s.container = container

	addr, err := container.Endpoint(s.ctx, "")
	s.Require().NoError(err)

	cache.ConnectWithAddr(addr, "")
}

func (s *CacheTestSuite) TearDownSuite() {
	s.container.Terminate(s.ctx)
}

func (s *CacheTestSuite) TearDownTest() {
	cache.Redis.FlushAll(s.ctx)
}

func (s *CacheTestSuite) TestEnqueueAndDequeue() {
	err := cache.Enqueue(s.ctx, `{"webhook_id":1}`)
	assert.NoError(s.T(), err)

	// dequeue in a goroutine since BLPop blocks
	result := make(chan string, 1)
	go func() {
		val, err := cache.Dequeue(s.ctx)
		assert.NoError(s.T(), err)
		result <- val
	}()

	select {
	case val := <-result:
		assert.Equal(s.T(), `{"webhook_id":1}`, val)
	case <-time.After(3 * time.Second):
		s.T().Fatal("dequeue timed out")
	}
}

func (s *CacheTestSuite) TestEnqueueRetryAndDequeueDueRetries() {
	payload := `{"webhook_id":2}`
	retryAt := time.Now().Add(-1 * time.Second) // already due

	err := cache.EnqueueRetry(s.ctx, payload, retryAt)
	assert.NoError(s.T(), err)

	time.Sleep(100 * time.Millisecond)

	jobs, err := cache.DequeueDueRetries(s.ctx)
	assert.NoError(s.T(), err)
	assert.Len(s.T(), jobs, 1)
	assert.Equal(s.T(), payload, jobs[0])
}

func (s *CacheTestSuite) TestEnqueueRetry_NotDueYet() {
	payload := `{"webhook_id":3}`
	retryAt := time.Now().Add(10 * time.Minute) // not due yet

	err := cache.EnqueueRetry(s.ctx, payload, retryAt)
	assert.NoError(s.T(), err)

	jobs, err := cache.DequeueDueRetries(s.ctx)
	assert.NoError(s.T(), err)
	assert.Len(s.T(), jobs, 0)
}

func (s *CacheTestSuite) TestIncrementEndpointFailure() {
	count, err := cache.IncrementEndpointFailure(s.ctx, "https://example.com")
	assert.NoError(s.T(), err)
	assert.Equal(s.T(), int64(1), count)

	count, err = cache.IncrementEndpointFailure(s.ctx, "https://example.com")
	assert.NoError(s.T(), err)
	assert.Equal(s.T(), int64(2), count)
}

func (s *CacheTestSuite) TestIsEndpointBlocked_NotBlocked() {
	blocked, err := cache.IsEndpointBlocked(s.ctx, "https://example.com", 5)
	assert.NoError(s.T(), err)
	assert.False(s.T(), blocked)
}

func (s *CacheTestSuite) TestIsEndpointBlocked_Blocked() {
	for i := 0; i < 5; i++ {
		cache.IncrementEndpointFailure(s.ctx, "https://bad-endpoint.com")
	}

	blocked, err := cache.IsEndpointBlocked(s.ctx, "https://bad-endpoint.com", 5)
	assert.NoError(s.T(), err)
	assert.True(s.T(), blocked)
}

func (s *CacheTestSuite) TestPushToDLQ_AndGet() {
	payload := `{"webhook_id":4}`

	err := cache.PushToDLQ(s.ctx, payload)
	assert.NoError(s.T(), err)

	jobs, err := cache.GetDLQJobs(s.ctx)
	assert.NoError(s.T(), err)
	assert.Len(s.T(), jobs, 1)
	assert.Equal(s.T(), payload, jobs[0])
}

func (s *CacheTestSuite) TestReplayDLQJob() {
	payload := `{"webhook_id":5}`

	err := cache.PushToDLQ(s.ctx, payload)
	assert.NoError(s.T(), err)

	err = cache.ReplayDLQJob(s.ctx, payload)
	assert.NoError(s.T(), err)

	// should be removed from DLQ
	jobs, err := cache.GetDLQJobs(s.ctx)
	assert.NoError(s.T(), err)
	assert.Len(s.T(), jobs, 0)

	// should be back in main queue
	result := make(chan string, 1)
	go func() {
		val, err := cache.Dequeue(s.ctx)
		assert.NoError(s.T(), err)
		result <- val
	}()

	select {
	case val := <-result:
		assert.Equal(s.T(), payload, val)
	case <-time.After(3 * time.Second):
		s.T().Fatal("dequeue timed out")
	}
}

func TestCacheTestSuite(t *testing.T) {
	suite.Run(t, new(CacheTestSuite))
}