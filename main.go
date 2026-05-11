package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
	"github.com/thebolarin/webhook-go/internal/cache"
	"github.com/thebolarin/webhook-go/internal/config"
	"github.com/thebolarin/webhook-go/internal/database"
	"github.com/thebolarin/webhook-go/internal/handler"
	internalmiddleware "github.com/thebolarin/webhook-go/internal/middleware"
	"github.com/thebolarin/webhook-go/internal/worker"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("error loading .env file")
	}

	cfg := config.Load()

	database.Connect(os.Getenv("DB_URL"))
	database.RunMigrations(os.Getenv("DB_URL"))
	cache.Connect()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	realCache := worker.NewRealCache(cfg.MaxEndpointFailures)
	realRepo := &worker.RealRepository{}
	realDelivery := &worker.HTTPDelivery{}

	pool := worker.NewPool(
		cfg.WorkerCount,
		cfg.WorkerQueueSize,
		cfg.MaxRetryDelay,
		cfg.MaxEndpointFailures,
		realCache,
		realRepo,
		realDelivery,
	)
	pool.Start(ctx)

	handler.Pool = pool

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(internalmiddleware.JSONContentType)

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		response := map[string]string{"message": "Hello, World!"}
		json.NewEncoder(w).Encode(response)
	})

	r.Post("/webhooks", handler.ProcessWebhook)
    r.Get("/webhooks/dlq", handler.GetDLQ)
	r.Get("/webhooks/{id}", handler.GetWebhook)
    r.Post("/webhooks/dlq/replay", handler.ReplayDLQ)

	server := &http.Server{
		 Addr:  cfg.AppPort,
		Handler: r,
	}

	// start server in a goroutine so it doesn't block
	go func() {
		log.Println("Server running on port 8000")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	// block until we receive an OS signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	// give in-flight HTTP requests 10 seconds to finish
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatal("server forced to shutdown:", err)
	}

	// cancel worker context so workers stop picking up new jobs
	cancel()

	// wait for all workers to finish their current job
	pool.Stop()

	log.Println("Server exited cleanly")
}