package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/thebolarin/webhook-go/internal/model"
)

type CacheClient interface {
	IsEndpointBlocked(ctx context.Context, endpoint string, max int64) (bool, error)
	EnqueueRetry(ctx context.Context, payload string, retryAt time.Time) error
	IncrementEndpointFailure(ctx context.Context, endpoint string) (int64, error)
	PushToDLQ(ctx context.Context, payload string) error
	Dequeue(ctx context.Context) (string, error)
	Enqueue(ctx context.Context, payload string) error
	DequeueDueRetries(ctx context.Context) ([]string, error)
}

type RepositoryClient interface {
	UpdateWebhookStatus(ctx context.Context, id int, status model.WebhookStatus, retries int, lastAttemptAt *time.Time, nextRetryAt *time.Time) error
}

type DeliveryClient interface {
	Deliver(url string, payload string) error
}

type Job struct {
	WebhookID int    `json:"webhook_id"`
	URL       string `json:"url"`
	Payload   string `json:"payload"`
	Retries   int    `json:"retries"`
	Delay     int    `json:"delay"`
	Attempt   int    `json:"attempt"`
}

type Pool struct {
	wg                  sync.WaitGroup
	workers             int
	maxRetryDelay       float64
	maxEndpointFailures int64
	cache               CacheClient
	repo                RepositoryClient
	delivery            DeliveryClient
}

func NewPool(workers int, queueSize int, maxRetryDelay float64, maxEndpointFailures int64, cache CacheClient, repo RepositoryClient, delivery DeliveryClient) *Pool {
	return &Pool{
		workers:             workers,
		maxRetryDelay:       maxRetryDelay,
		maxEndpointFailures: maxEndpointFailures,
		cache:               cache,
		repo:                repo,
		delivery:            delivery,
	}
}

func (p *Pool) Start(ctx context.Context) {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)

		workerID := i + 1

		go func(id int) {
			defer p.wg.Done()
			p.runWorker(ctx, id)
		}(workerID)
	}

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		p.runRetryScheduler(ctx)
	}()

	fmt.Printf("Worker pool started with %d workers\n", p.workers)
}

func (p *Pool) runWorker(ctx context.Context, workerID int) {
	for {
		select {
		case <-ctx.Done():
			log.Printf("worker %d shutting down", workerID)
			return
		default:
			raw, err := p.cache.Dequeue(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Printf("worker %d dequeue error: %v", workerID, err)
				continue
			}

			var job Job
			if err := json.Unmarshal([]byte(raw), &job); err != nil {
				log.Printf("worker %d invalid job: %v", workerID, err)
				continue
			}

			p.process(ctx, workerID, job)
		}
	}
}

func (p *Pool) runRetryScheduler(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			jobs, err := p.cache.DequeueDueRetries(ctx)
			if err != nil {
				log.Printf("retry scheduler error: %v", err)
				continue
			}
			for _, raw := range jobs {
				if err := p.cache.Enqueue(ctx, raw); err != nil {
					log.Printf("retry scheduler enqueue error: %v", err)
				}
			}
		}
	}
}

func (p *Pool) Submit(job Job) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return p.cache.Enqueue(context.Background(), string(payload))
}

func (p *Pool) Stop() {
	p.wg.Wait()
	fmt.Println("Worker pool stopped")
}

func (p *Pool) process(ctx context.Context, workerID int, job Job) {
	log.Printf("worker %d processing webhook %d attempt %d", workerID, job.WebhookID, job.Attempt+1)

	blocked, err := p.cache.IsEndpointBlocked(ctx, job.URL, p.maxEndpointFailures)
	if err != nil {
		log.Printf("worker %d could not check endpoint status: %v", workerID, err)
	}
	if blocked {
		log.Printf("worker %d endpoint %s is blocked, skipping webhook %d", workerID, job.URL, job.WebhookID)
		now := time.Now()
		p.repo.UpdateWebhookStatus(ctx, job.WebhookID, model.StatusFailed, job.Attempt, &now, nil)
		return
	}

	now := time.Now()
	err = p.delivery.Deliver(job.URL, job.Payload)
	if err == nil {
		p.repo.UpdateWebhookStatus(ctx, job.WebhookID, model.StatusSuccessful, job.Attempt+1, &now, nil)
		log.Printf("worker %d delivered webhook %d", workerID, job.WebhookID)
		return
	}

	log.Printf("worker %d failed webhook %d: %v", workerID, job.WebhookID, err)

	nextDelay := calculateBackoff(job.Attempt)
	if nextDelay > p.maxRetryDelay {
		log.Printf("worker %d webhook %d exceeded max retry delay, marking failed", workerID, job.WebhookID)
		p.cache.IncrementEndpointFailure(ctx, job.URL)
		p.repo.UpdateWebhookStatus(ctx, job.WebhookID, model.StatusFailed, job.Attempt+1, &now, nil)

		payload, err := json.Marshal(job)
		if err != nil {
			log.Printf("worker %d could not marshal DLQ job: %v", workerID, err)
			return
		}
		if err := p.cache.PushToDLQ(ctx, string(payload)); err != nil {
			log.Printf("worker %d could not push to DLQ: %v", workerID, err)
		} else {
			log.Printf("worker %d pushed webhook %d to DLQ", workerID, job.WebhookID)
		}
		return
	}

	retryAt := time.Now().Add(time.Duration(nextDelay) * time.Second)
	job.Attempt++

	payload, err := json.Marshal(job)
	if err != nil {
		log.Printf("worker %d could not marshal retry job: %v", workerID, err)
		return
	}

	if err := p.cache.EnqueueRetry(ctx, string(payload), retryAt); err != nil {
		log.Printf("worker %d could not enqueue retry: %v", workerID, err)
		return
	}

	p.repo.UpdateWebhookStatus(ctx, job.WebhookID, model.StatusPending, job.Attempt, &now, &retryAt)
	log.Printf("worker %d scheduled retry for webhook %d in %.0fs", workerID, job.WebhookID, nextDelay)
}

func calculateBackoff(attempt int) float64 {
	return math.Pow(2, float64(attempt))
}

func deliver(url string, payload string) error {
	resp, err := http.Post(url, "application/json", strings.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("delivery failed with status %d", resp.StatusCode)
	}

	return nil
}