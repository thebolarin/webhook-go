package worker

import (
	"context"
	"time"

	"github.com/thebolarin/webhook-go/internal/model"
	"github.com/thebolarin/webhook-go/internal/repository"
)

type RealRepository struct{}

func (r *RealRepository) UpdateWebhookStatus(ctx context.Context, id int, status model.WebhookStatus, retries int, lastAttemptAt *time.Time, nextRetryAt *time.Time) error {
	return repository.UpdateWebhookStatus(ctx, id, status, retries, lastAttemptAt, nextRetryAt)
}