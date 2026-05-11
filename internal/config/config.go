package config

import (
	"os"
	"strconv"
)

type Config struct {
	AppPort             string
	RedisAddress		string
	RedisPassword		string
	WorkerCount         int
	WorkerQueueSize     int
	MaxRetryDelay       float64
	MaxEndpointFailures int64
}

func Load() *Config {
	return &Config{
		AppPort:             getStr("APP_PORT", ":8000"),
		RedisAddress:       getStr("REDIS_ADDRESS", ""),
		RedisPassword:       getStr("REDIS_PASSWORD", ""),
		WorkerCount:         getInt("WORKER_COUNT", 5),
		WorkerQueueSize:     getInt("WORKER_QUEUE_SIZE", 100),
		MaxRetryDelay:       getFloat("MAX_RETRY_DELAY", 60),
		MaxEndpointFailures: int64(getInt("MAX_ENDPOINT_FAILURES", 5)),
	}
}

func getStr(key string, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}