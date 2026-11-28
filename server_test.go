package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	items []Item
	down  bool
}

func (f *fakeStore) Ping(context.Context) error {
	if f.down {
		return errors.New("down")
	}
	return nil
}

func (f *fakeStore) ListItems(context.Context) ([]Item, error) { return f.items, nil }

func (f *fakeStore) AddItem(_ context.Context, name string) (Item, error) {
	i := Item{ID: int64(len(f.items) + 1), Name: name, CreatedAt: time.Now()}
	f.items = append(f.items, i)
	return i, nil
}

func serve(t *testing.T, store Store, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	NewServer(store, slog.New(slog.NewTextHandler(io.Discard, nil))).ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	store := &fakeStore{}
	if rec := serve(t, store, "GET", "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("/healthz: %d", rec.Code)
	}
	if rec := serve(t, store, "GET", "/readyz", ""); rec.Code != http.StatusOK {
		t.Errorf("/readyz: %d", rec.Code)
	}
	store.down = true
	if rec := serve(t, store, "GET", "/readyz", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/readyz with the database down: %d, want 503", rec.Code)
	}
	if rec := serve(t, store, "GET", "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("/healthz with the database down: %d, want 200", rec.Code)
	}
}

func TestItems(t *testing.T) {
	store := &fakeStore{}

	rec := serve(t, store, "POST", "/items", `{"name": " first "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /items: %d %s", rec.Code, rec.Body)
	}
	var created Item
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || created.Name != "first" {
		t.Fatalf("created %+v, %v", created, err)
	}

	rec = serve(t, store, "GET", "/items", "")
	var items []Item
	if err := json.NewDecoder(rec.Body).Decode(&items); err != nil || len(items) != 1 {
		t.Fatalf("GET /items: %d items, %v", len(items), err)
	}

	for _, body := range []string{``, `{}`, `{"name": "  "}`, `not json`, `{"name": "` + strings.Repeat("a", 201) + `"}`} {
		if rec := serve(t, store, "POST", "/items", body); rec.Code != http.StatusBadRequest {
			t.Errorf("POST /items %q: %d, want 400", body, rec.Code)
		}
	}
}
