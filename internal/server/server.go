package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/eth-cscs/lbcd-ng/internal/agent"
)

type SnapshotProvider interface {
	Snapshot() agent.Snapshot
}

type Handler struct {
	provider   SnapshotProvider
	staleAfter time.Duration
	now        func() time.Time
	mux        *http.ServeMux
}

func New(provider SnapshotProvider, staleAfter time.Duration) *Handler {
	h := &Handler{
		provider:   provider,
		staleAfter: staleAfter,
		now:        time.Now,
		mux:        http.NewServeMux(),
	}
	h.mux.HandleFunc("GET /weight", h.weight)
	h.mux.HandleFunc("GET /healthz", h.health)
	h.mux.HandleFunc("GET /status", h.status)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) weight(w http.ResponseWriter, _ *http.Request) {
	snapshot := h.provider.Snapshot()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if !h.fresh(snapshot) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("0\n"))
		return
	}
	_, _ = w.Write([]byte(snapshot.WeightText))
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	snapshot := h.provider.Snapshot()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if !h.fresh(snapshot) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unhealthy\n"))
		return
	}
	_, _ = w.Write([]byte("ok\n"))
}

func (h *Handler) status(w http.ResponseWriter, _ *http.Request) {
	snapshot := h.provider.Snapshot()
	if snapshot.Ready && !h.fresh(snapshot) {
		snapshot.State = "stale"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (h *Handler) fresh(snapshot agent.Snapshot) bool {
	if !snapshot.Ready || snapshot.UpdatedAt == nil {
		return false
	}
	age := h.now().Sub(*snapshot.UpdatedAt)
	return age >= 0 && age <= h.staleAfter
}
