package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Item is what the example API stores.
type Item struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store keeps items. Postgres in the cluster, a fake in tests.
type Store interface {
	Ping(ctx context.Context) error
	ListItems(ctx context.Context) ([]Item, error)
	AddItem(ctx context.Context, name string) (Item, error)
}

// NewServer routes the API and the health endpoints.
func NewServer(store Store, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// Liveness: the process answers. Restarting it wouldn't fix the
	// database, so it doesn't check it.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// Readiness: it can serve. Out of the Service's endpoints until then.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := store.Ping(ctx); err != nil {
			http.Error(w, "database unreachable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET /items", func(w http.ResponseWriter, r *http.Request) {
		items, err := store.ListItems(r.Context())
		if err != nil {
			log.Error("listing items", "error", err)
			http.Error(w, "cannot list items", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
	mux.HandleFunc("POST /items", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			http.Error(w, "expected a JSON body: {\"name\": \"...\"}", http.StatusBadRequest)
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" || len(in.Name) > 200 {
			http.Error(w, "name is required, at most 200 characters", http.StatusBadRequest)
			return
		}
		item, err := store.AddItem(r.Context(), in.Name)
		if err != nil {
			log.Error("adding an item", "error", err)
			http.Error(w, "cannot add the item", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, item)
	})

	return logRequests(log, mux)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// logRequests logs every request but the probes, which the kubelet sends
// every 10 seconds.
func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start))
	})
}
