package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/thebolarin/webhook-go/internal/model"
	"github.com/thebolarin/webhook-go/internal/cache"
	"github.com/thebolarin/webhook-go/internal/repository"
	appvalidator "github.com/thebolarin/webhook-go/internal/validator"
	"github.com/thebolarin/webhook-go/internal/worker"
)

type ReplayRequest struct {
	WebhookID int `json:"webhook_id"`
}

var Pool *worker.Pool

func GetWebhook(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid id"})
		return
	}

	webhook, err := repository.GetWebhookByID(r.Context(), id)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "webhook not found"})
		return
	}

	json.NewEncoder(w).Encode(webhook)
}

func ProcessWebhook(w http.ResponseWriter, r *http.Request) {
	var req model.CreateWebhookRequest

	if !appvalidator.Validate(w, r, &req) {
		return
	}

	webhook, err := repository.CreateWebhook(r.Context(), req)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "could not create webhook"})
		return
	}

	if err := Pool.Submit(worker.Job{
		WebhookID: webhook.ID,
		URL:       webhook.Endpoint,
		Payload:   string(webhook.Payload),
		Retries:   webhook.Retries,
		Delay:     webhook.Delay,
	}); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "could not queue webhook"})
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(webhook)
}

func GetDLQ(w http.ResponseWriter, r *http.Request) {
	jobs, err := cache.GetDLQJobs(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "could not fetch DLQ"})
		return
	}

	parsed := []worker.Job{}
	for _, raw := range jobs {
		var job worker.Job
		if err := json.Unmarshal([]byte(raw), &job); err == nil {
			parsed = append(parsed, job)
		}
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"count": len(parsed),
		"jobs":  parsed,
	})
}

func ReplayDLQ(w http.ResponseWriter, r *http.Request) {
	var req ReplayRequest
	if !appvalidator.Validate(w, r, &req) {
		return
	}

	jobs, err := cache.GetDLQJobs(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "could not fetch DLQ"})
		return
	}

	for _, raw := range jobs {
		var job worker.Job
		if err := json.Unmarshal([]byte(raw), &job); err != nil {
			continue
		}
		if job.WebhookID == req.WebhookID {
			job.Attempt = 0
			replayed, _ := json.Marshal(job)
			if err := cache.ReplayDLQJob(r.Context(), raw); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "could not replay job"})
				return
			}
			_ = replayed
			repository.UpdateWebhookStatus(r.Context(), job.WebhookID, model.StatusPending, 0, nil, nil)
			json.NewEncoder(w).Encode(map[string]string{"message": "webhook queued for replay"})
			return
		}
	}

	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(map[string]string{"error": "webhook not found in DLQ"})
}