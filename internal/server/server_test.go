package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/eth-cscs/lbcd-ng/internal/agent"
)

type staticProvider struct{ snapshot agent.Snapshot }

func (s staticProvider) Snapshot() agent.Snapshot { return s.snapshot }

func TestWeightStartupIsExplicit(t *testing.T) {
	handler := New(staticProvider{agent.Snapshot{State: "starting", WeightText: "0\n"}}, 10*time.Second)
	request := httptest.NewRequest(http.MethodGet, "/weight", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() != "0\n" {
		t.Fatalf("got status %d body %q", recorder.Code, recorder.Body.String())
	}
}

func TestWeightServesFreshCachedInteger(t *testing.T) {
	now := time.Now().UTC()
	handler := New(staticProvider{agent.Snapshot{
		State: "ready", Ready: true, Weight: 42, WeightText: "42\n", UpdatedAt: &now,
	}}, 10*time.Second)
	request := httptest.NewRequest(http.MethodGet, "/weight", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "42\n" {
		t.Fatalf("got status %d body %q", recorder.Code, recorder.Body.String())
	}
}

func TestStaleWeightAndStatus(t *testing.T) {
	now := time.Now().UTC()
	updated := now.Add(-11 * time.Second)
	handler := New(staticProvider{agent.Snapshot{
		State: "degraded", Ready: true, Weight: 42, WeightText: "42\n", UpdatedAt: &updated,
	}}, 10*time.Second)
	handler.now = func() time.Time { return now }

	weightRecorder := httptest.NewRecorder()
	handler.ServeHTTP(weightRecorder, httptest.NewRequest(http.MethodGet, "/weight", nil))
	if weightRecorder.Code != http.StatusServiceUnavailable || weightRecorder.Body.String() != "0\n" {
		t.Fatalf("got status %d body %q", weightRecorder.Code, weightRecorder.Body.String())
	}

	statusRecorder := httptest.NewRecorder()
	handler.ServeHTTP(statusRecorder, httptest.NewRequest(http.MethodGet, "/status", nil))
	var status agent.Snapshot
	if err := json.Unmarshal(statusRecorder.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.State != "stale" {
		t.Fatalf("state = %q, want stale", status.State)
	}
}
