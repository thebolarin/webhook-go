CREATE TABLE webhooks (
    id SERIAL PRIMARY KEY,
    order_id VARCHAR(255) UNIQUE NOT NULL,
    endpoint VARCHAR(512) NOT NULL,
    event VARCHAR(255),
    payload JSONB NOT NULL,
    retries INT DEFAULT 0,
    delay INT DEFAULT 0,
    status VARCHAR(50) DEFAULT 'pending',
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    last_attempt_at TIMESTAMP,
    next_retry_at TIMESTAMP
);