package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpsURLNormalizesWildcardAddress(t *testing.T) {
	tests := map[string]string{
		":8085":          "http://127.0.0.1:8085",
		"127.0.0.1:8085": "http://127.0.0.1:8085",
		"localhost:8085": "http://localhost:8085",
	}
	for address, want := range tests {
		if got := opsURL(address); got != want {
			t.Fatalf("opsURL(%q) = %q, want %q", address, got, want)
		}
	}
}

func TestLivezAcceptsSuccessfulLiveness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/livez" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("AGENTGO_OPS_ADDR", server.Listener.Addr().String())
	if err := livez(); err != nil {
		t.Fatalf("livez() error = %v", err)
	}
}

func TestReadyzAcceptsOnlySuccessfulReadiness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("AGENTGO_OPS_ADDR", server.Listener.Addr().String())
	if err := readyz(); err != nil {
		t.Fatalf("readyz() error = %v", err)
	}
}

func TestReadyzRejectsFailedReadiness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	t.Setenv("AGENTGO_OPS_ADDR", server.Listener.Addr().String())
	if err := readyz(); err == nil {
		t.Fatal("readyz() unexpectedly succeeded")
	}
}
