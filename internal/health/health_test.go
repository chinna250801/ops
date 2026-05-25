package health

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func extractHostPort(t *testing.T, srv *httptest.Server) (string, int) {
	t.Helper()
	addr := srv.Listener.Addr().String()
	host, portStr, err := netSplitHostPort(addr)
	if err != nil {
		t.Fatalf("parse addr %s: %v", addr, err)
	}
	port, _ := strconv.Atoi(portStr)
	return host, port
}

func netSplitHostPort(addr string) (string, string, error) {
	idx := strings.LastIndex(addr, ":")
	if idx < 0 {
		return "", "", fmt.Errorf("no port in %s", addr)
	}
	return addr[:idx], addr[idx+1:], nil
}

func TestCheckHTTPHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	result := checker.CheckHTTP(context.Background(), host, port, "/", time.Second, time.Second)
	if !result.Passed {
		t.Fatalf("expected healthy, got: %s", result.Message)
	}
}

func TestCheckHTTPUnhealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	result := checker.CheckHTTP(context.Background(), host, port, "/", time.Second, time.Second)
	if result.Passed {
		t.Fatal("expected unhealthy")
	}
}

func TestCheckHTTPConnectionRefused(t *testing.T) {
	checker := NewChecker()
	result := checker.CheckHTTP(context.Background(), "127.0.0.1", 1, "/", time.Second, time.Second)
	if result.Passed {
		t.Fatal("expected failure for connection refused")
	}
	if result.Message == "" {
		t.Fatal("expected error message")
	}
}

func TestCheckHTTPWithCustomPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	result := checker.CheckHTTP(context.Background(), host, port, "/healthz", time.Second, time.Second)
	if !result.Passed {
		t.Fatalf("expected healthy at /healthz, got: %s", result.Message)
	}
}

func TestCheckHTTPCustomPort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	result := checker.CheckHTTP(context.Background(), host, port, "/", time.Second, time.Second)
	if !result.Passed {
		t.Fatalf("expected healthy, got: %s", result.Message)
	}
}

func TestWaitForHealthySuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	err := checker.WaitForHealthy(context.Background(), host, port, "/", 5*time.Second)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestWaitForHealthyTimeout(t *testing.T) {
	checker := NewChecker()
	err := checker.WaitForHealthy(context.Background(), "127.0.0.1", 1, "/", time.Second)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestWaitForHealthyContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := checker.WaitForHealthy(ctx, host, port, "/", 10*time.Second)
	if err == nil {
		t.Fatal("expected error due to cancelled context")
	}
}

func TestWaitForHealthyEventuallyHealthy(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	err := checker.WaitForHealthy(context.Background(), host, port, "/", 10*time.Second)
	if err != nil {
		t.Fatalf("expected eventual success, got: %v", err)
	}
	if attempts.Load() < 2 {
		t.Fatalf("expected at least 2 attempts, got %d", attempts.Load())
	}
}

func TestLatencyRecorded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	checker := NewChecker()
	host, port := extractHostPort(t, srv)

	result := checker.CheckHTTP(context.Background(), host, port, "/", time.Second, time.Second)
	if !result.Passed {
		t.Fatalf("expected healthy, got: %s", result.Message)
	}
	if result.Latency <= 0 {
		t.Fatal("expected positive latency")
	}
}
