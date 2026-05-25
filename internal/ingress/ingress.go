package ingress

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ops/runtime/internal/types"
)

type Ingress interface {
	AddRoute(ctx context.Context, svc *types.Service, target string) error
	RemoveRoute(ctx context.Context, serviceID string) error
	ListRoutes(ctx context.Context) ([]Route, error)
}

type Route struct {
	ServiceID string `json:"service_id"`
	Domain    string `json:"domain"`
	Target    string `json:"target"`
}

type CaddyIngress struct {
	configDir string
	adminAddr string
}

func NewCaddy(configDir string) *CaddyIngress {
	return &CaddyIngress{
		configDir: configDir,
		adminAddr: "http://localhost:2019",
	}
}

func (c *CaddyIngress) AddRoute(ctx context.Context, svc *types.Service, target string) error {
	if svc.Internal {
		return nil
	}

	domain := svc.Domain
	if domain == "" {
		domain = fmt.Sprintf("%s.%s.local", svc.AppName, svc.Name)
	}

	routeConfig := map[string]interface{}{
		"@id": fmt.Sprintf("service-%s", svc.ID),
		"match": []map[string]interface{}{
			{"host": []string{domain}},
		},
		"handle": []map[string]interface{}{
			{
				"handler": "reverse_proxy",
				"upstreams": []map[string]interface{}{
					{"dial": target},
				},
			},
		},
	}

	return c.applyConfig(ctx, routeConfig)
}

func (c *CaddyIngress) RemoveRoute(ctx context.Context, serviceID string) error {
	req, err := http.NewRequestWithContext(ctx, "DELETE",
		fmt.Sprintf("%s/config/apps/http/servers/ops/routes/%s", c.adminAddr, serviceID), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("remove caddy route: %w", err)
	}
	resp.Body.Close()
	return nil
}

func (c *CaddyIngress) ListRoutes(ctx context.Context) ([]Route, error) {
	resp, err := http.Get(fmt.Sprintf("%s/config/apps/http/servers/ops/routes", c.adminAddr))
	if err != nil {
		return nil, fmt.Errorf("list caddy routes: %w", err)
	}
	defer resp.Body.Close()
	var routes []Route
	if err := json.NewDecoder(resp.Body).Decode(&routes); err != nil {
		return nil, err
	}
	return routes, nil
}

func (c *CaddyIngress) applyConfig(ctx context.Context, route map[string]interface{}) error {
	cfg := map[string]interface{}{
		"apps": map[string]interface{}{
			"http": map[string]interface{}{
				"servers": map[string]interface{}{
					"ops": map[string]interface{}{
						"listen": []string{":80", ":443"},
						"routes": []map[string]interface{}{route},
					},
				},
			},
		},
	}

	body, err := json.Marshal(cfg)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST",
		fmt.Sprintf("%s/load", c.adminAddr), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("apply caddy config: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("caddy config error: %s", resp.Status)
	}
	return nil
}

func EnsureCaddyRunning(configDir string) error {
	caddyBin, err := exec.LookPath("caddy")
	if err != nil {
		return fmt.Errorf("caddy not found in PATH: %w", err)
	}

	caddyfile := filepath.Join(configDir, "Caddyfile")
	if err := os.MkdirAll(configDir, 0750); err != nil {
		return fmt.Errorf("create caddy config dir: %w", err)
	}

	initialConfig := `{
	admin localhost:2019
}

:80 {
	respond "ops runtime"
}
`
	if err := os.WriteFile(caddyfile, []byte(initialConfig), 0600); err != nil {
		return fmt.Errorf("write initial caddyfile: %w", err)
	}

	cmd := exec.Command(caddyBin, "run", "--config", caddyfile)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start caddy: %w", err)
	}

	go func() {
		cmd.Wait()
	}()

	return nil
}
