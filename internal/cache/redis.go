package cache

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

var Redis *redis.Client

const (
	WebhookQueueKey         = "webhook:queue"
	WebhookRetryKey         = "webhook:retry"
	WebhookFailedEndpoints  = "webhook:failed_endpoints"
	WebhookDLQKey           = "webhook:dlq"
	MaxEndpointFailures     = 5
)

func Connect() {
	client := redis.NewClient(&redis.Options{
		Addr:     os.Getenv("REDIS_ADDR"),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       0,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatal("could not connect to redis:", err)
	}

	Redis = client
	fmt.Println("Redis connected successfully")
}

func Enqueue(ctx context.Context, payload string) error {
	return Redis.RPush(ctx, WebhookQueueKey, payload).Err()
}

func Dequeue(ctx context.Context) (string, error) {
	result, err := Redis.BLPop(ctx, 0, WebhookQueueKey).Result()
	if err != nil {
		return "", err
	}
	return result[1], nil
}

func EnqueueRetry(ctx context.Context, payload string, retryAt time.Time) error {
	return Redis.ZAdd(ctx, WebhookRetryKey, redis.Z{
		Score:  float64(retryAt.Unix()),
		Member: payload,
	}).Err()
}

func DequeueDueRetries(ctx context.Context) ([]string, error) {
	now := float64(time.Now().Unix())
	results, err := Redis.ZRangeByScore(ctx, WebhookRetryKey, &redis.ZRangeBy{
		Min: "0",
		Max: fmt.Sprintf("%f", now),
	}).Result()
	if err != nil {
		return nil, err
	}

	if len(results) > 0 {
		Redis.ZRemRangeByScore(ctx, WebhookRetryKey, "0", fmt.Sprintf("%f", now))
	}

	return results, nil
}

func IncrementEndpointFailure(ctx context.Context, endpoint string) (int64, error) {
	return Redis.HIncrBy(ctx, WebhookFailedEndpoints, endpoint, 1).Result()
}

func IsEndpointBlocked(ctx context.Context, endpoint string, max int64) (bool, error) {
	count, err := Redis.HGet(ctx, WebhookFailedEndpoints, endpoint).Int64()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return count >= max, nil
}

func PushToDLQ(ctx context.Context, payload string) error {
	return Redis.RPush(ctx, WebhookDLQKey, payload).Err()
}

func GetDLQJobs(ctx context.Context) ([]string, error) {
	return Redis.LRange(ctx, WebhookDLQKey, 0, -1).Result()
}

func ReplayDLQJob(ctx context.Context, payload string) error {
	removed, err := Redis.LRem(ctx, WebhookDLQKey, 1, payload).Result()
	if err != nil {
		return err
	}
	if removed == 0 {
		return fmt.Errorf("job not found in DLQ")
	}
	return Enqueue(ctx, payload)
}

func ConnectWithAddr(addr string, password string) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       0,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatal("could not connect to redis:", err)
	}

	Redis = client
	fmt.Println("Redis connected successfully")
}