package model

import "time"

type WebhookStatus string

const (
	StatusPending    WebhookStatus = "pending"
	StatusSuccessful WebhookStatus = "successful"
	StatusFailed     WebhookStatus = "failed"
)

type Webhook struct {
	ID            int           `db:"id"             json:"id"`
	OrderID       string        `db:"order_id"       json:"order_id"`
	Endpoint      string        `db:"endpoint"       json:"endpoint"`
	Event         *string       `db:"event"          json:"event"`
	Payload       []byte        `db:"payload"        json:"payload"`
	Retries       int           `db:"retries"        json:"retries"`
	Delay         int           `db:"delay"          json:"delay"`
	Status        WebhookStatus `db:"status"         json:"status"`
	CreatedAt     time.Time     `db:"created_at"     json:"created_at"`
	UpdatedAt     time.Time     `db:"updated_at"     json:"updated_at"`
	LastAttemptAt *time.Time    `db:"last_attempt_at" json:"last_attempt_at"`
	NextRetryAt   *time.Time    `db:"next_retry_at"  json:"next_retry_at"`
}

type CreateWebhookRequest struct {
	OrderID  string                 `json:"order_id"  validate:"required,max=255"`
	Endpoint string                 `json:"endpoint"  validate:"required,url,max=512"`
	Event    *string                `json:"event"     validate:"omitempty,max=255"`
	Retries  int                    `json:"retries"   validate:"min=0"`
	Delay    int                    `json:"delay"     validate:"min=0"`
	Payload  map[string]interface{} `json:"payload"   validate:"required"`
}

type UpdateWebhookRequest struct {
	Retries       int            `json:"retries"`
	Delay         int            `json:"delay"`
	Status        WebhookStatus  `json:"status"`
	LastAttemptAt *time.Time     `json:"last_attempt_at"`
	NextRetryAt   *time.Time     `json:"next_retry_at"`
}