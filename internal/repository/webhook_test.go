package repository_test

import (
	"context"
	"fmt"
	"runtime"
	"path/filepath"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/thebolarin/webhook-go/internal/database"
	"github.com/thebolarin/webhook-go/internal/model"
	"github.com/thebolarin/webhook-go/internal/repository"
)

type RepositoryTestSuite struct {
	suite.Suite
	container *postgres.PostgresContainer
	ctx       context.Context
}

func (s *RepositoryTestSuite) SetupSuite() {
	s.ctx = context.Background()

	container, err := postgres.RunContainer(s.ctx,
		testcontainers.WithImage("postgres:15"),
		postgres.WithDatabase("webhook_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	s.Require().NoError(err)
	s.container = container

	dsn, err := container.ConnectionString(s.ctx, "sslmode=disable")
	s.Require().NoError(err)

	db, err := sqlx.Connect("postgres", dsn)
	s.Require().NoError(err)

	database.DB = db

	// find project root by walking up from current directory
	_, filename, _, _ := runtime.Caller(0)
	projectRoot := filepath.Join(filepath.Dir(filename), "../..")
	migrationsPath := fmt.Sprintf("file://%s/db/migrations", projectRoot)

	m, err := migrate.New(migrationsPath, dsn)
	s.Require().NoError(err)

	err = m.Up()
	s.Require().True(err == nil || err == migrate.ErrNoChange)
}

func (s *RepositoryTestSuite) TearDownSuite() {
	s.container.Terminate(s.ctx)
}

func (s *RepositoryTestSuite) TearDownTest() {
	database.DB.Exec("DELETE FROM webhooks")
}

func (s *RepositoryTestSuite) TestCreateWebhook_Success() {
	req := model.CreateWebhookRequest{
		OrderID:  "order-001",
		Endpoint: "https://example.com",
		Event:    strPtr("order.created"),
		Payload:  map[string]interface{}{"amount": 100},
		Retries:  0,
		Delay:    0,
	}

	webhook, err := repository.CreateWebhook(s.ctx, req)

	assert.NoError(s.T(), err)
	assert.NotZero(s.T(), webhook.ID)
	assert.Equal(s.T(), "order-001", webhook.OrderID)
	assert.Equal(s.T(), "https://example.com", webhook.Endpoint)
	assert.Equal(s.T(), model.StatusPending, webhook.Status)
}

func (s *RepositoryTestSuite) TestCreateWebhook_DuplicateOrderID() {
	req := model.CreateWebhookRequest{
		OrderID:  "order-002",
		Endpoint: "https://example.com",
		Payload:  map[string]interface{}{"amount": 100},
	}

	_, err := repository.CreateWebhook(s.ctx, req)
	assert.NoError(s.T(), err)

	_, err = repository.CreateWebhook(s.ctx, req)
	assert.Error(s.T(), err, "duplicate order_id should fail")
}

func (s *RepositoryTestSuite) TestGetWebhookByID_Success() {
	req := model.CreateWebhookRequest{
		OrderID:  "order-003",
		Endpoint: "https://example.com",
		Payload:  map[string]interface{}{"amount": 100},
	}

	created, err := repository.CreateWebhook(s.ctx, req)
	assert.NoError(s.T(), err)

	fetched, err := repository.GetWebhookByID(s.ctx, created.ID)
	assert.NoError(s.T(), err)
	assert.Equal(s.T(), created.ID, fetched.ID)
	assert.Equal(s.T(), created.OrderID, fetched.OrderID)
}

func (s *RepositoryTestSuite) TestGetWebhookByID_NotFound() {
	_, err := repository.GetWebhookByID(s.ctx, 99999)
	assert.Error(s.T(), err)
}

func (s *RepositoryTestSuite) TestUpdateWebhookStatus_Success() {
	req := model.CreateWebhookRequest{
		OrderID:  "order-004",
		Endpoint: "https://example.com",
		Payload:  map[string]interface{}{"amount": 100},
	}

	created, err := repository.CreateWebhook(s.ctx, req)
	assert.NoError(s.T(), err)

	err = repository.UpdateWebhookStatus(s.ctx, created.ID, model.StatusSuccessful, 1, nil, nil)
	assert.NoError(s.T(), err)

	fetched, err := repository.GetWebhookByID(s.ctx, created.ID)
	assert.NoError(s.T(), err)
	assert.Equal(s.T(), model.StatusSuccessful, fetched.Status)
	assert.Equal(s.T(), 1, fetched.Retries)
}

func TestRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(RepositoryTestSuite))
}

func strPtr(s string) *string {
	return &s
}