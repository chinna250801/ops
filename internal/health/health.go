package health

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

type Checker struct {
	client *http.Client
}

type CheckResult struct {
	Passed  bool
	Message string
	Latency time.Duration
}

func NewChecker() *Checker {
	return &Checker{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Checker) CheckHTTP(ctx context.Context, host string, port int, path string, interval, timeout time.Duration) CheckResult {
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	url := fmt.Sprintf("http://%s%s", addr, path)

	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return CheckResult{Message: fmt.Sprintf("request error: %v", err)}
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return CheckResult{Message: fmt.Sprintf("http error: %v", err)}
	}
	defer resp.Body.Close()

	latency := time.Since(start)

	if resp.StatusCode >= 200 && resp.StatusCode < 500 {
		return CheckResult{
			Passed:  true,
			Message: fmt.Sprintf("HTTP %d", resp.StatusCode),
			Latency: latency,
		}
	}

	return CheckResult{
		Message: fmt.Sprintf("HTTP %d", resp.StatusCode),
		Latency: latency,
	}
}

func (c *Checker) WaitForHealthy(ctx context.Context, host string, port int, path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		result := c.CheckHTTP(ctx, host, port, path, 0, timeout)
		if result.Passed {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("health check timed out after %v", timeout)
}
