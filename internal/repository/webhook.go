package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/thebolarin/webhook-go/internal/database"
	"github.com/thebolarin/webhook-go/internal/model"
)

func CreateWebhook(ctx context.Context, req model.CreateWebhookRequest) (*model.Webhook, error) {
	webhook := &model.Webhook{}

	payload, err := json.Marshal(req.Payload)
	if err != nil {
		return nil, err
	}

	query := `
		INSERT INTO webhooks (order_id, endpoint, event, payload, retries, delay)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, order_id, endpoint, event, payload, retries, delay, status, created_at, updated_at, last_attempt_at, next_retry_at
	`

	err = database.DB.QueryRowxContext(ctx, query,
		req.OrderID,
		req.Endpoint,
		req.Event,
		payload,
		req.Retries,
		req.Delay,
	).StructScan(webhook)
	if err != nil {
		return nil, err
	}

	return webhook, nil
}

func GetWebhookByID(ctx context.Context, id int) (*model.Webhook, error) {
	webhook := &model.Webhook{}

	query := `SELECT * FROM webhooks WHERE id = $1`

	err := database.DB.QueryRowxContext(ctx, query, id).StructScan(webhook)
	if err != nil {
		return nil, err
	}

	return webhook, nil
}

func UpdateWebhookStatus(ctx context.Context, id int, status model.WebhookStatus, retries int, lastAttemptAt *time.Time, nextRetryAt *time.Time) error {
	query := `
		UPDATE webhooks 
		SET status = $1, retries = $2, last_attempt_at = $3, next_retry_at = $4, updated_at = NOW()
		WHERE id = $5
	`

	_, err := database.DB.ExecContext(ctx, query, status, retries, lastAttemptAt, nextRetryAt, id)
	return err
}