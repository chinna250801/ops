package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ops/runtime/internal/types"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func New(addr string) *Client {
	return &Client{
		baseURL: "http://" + addr,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) do(method, path string, body, result interface{}) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, c.baseURL+"/api/v1"+path, &buf)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var errResp struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&errResp)
		if errResp.Error != "" {
			return fmt.Errorf("api error: %s", errResp.Error)
		}
		return fmt.Errorf("api error: status %d", resp.StatusCode)
	}
	if result != nil && resp.StatusCode != http.StatusNoContent {
		return json.NewDecoder(resp.Body).Decode(result)
	}
	return nil
}

func (c *Client) CreateApp(ctx context.Context, name, description string) (*types.App, error) {
	var app types.App
	err := c.do("POST", "/apps", map[string]string{
		"name": name, "description": description,
	}, &app)
	if err != nil {
		return nil, err
	}
	return &app, nil
}

func (c *Client) ListApps(ctx context.Context) ([]*types.App, error) {
	var apps []*types.App
	err := c.do("GET", "/apps", nil, &apps)
	if err != nil {
		return nil, err
	}
	return apps, nil
}

func (c *Client) GetApp(ctx context.Context, name string) (*types.App, error) {
	var app types.App
	err := c.do("GET", "/apps/"+name, nil, &app)
	if err != nil {
		return nil, err
	}
	return &app, nil
}

func (c *Client) DeleteApp(ctx context.Context, name string) error {
	return c.do("DELETE", "/apps/"+name, nil, nil)
}

func (c *Client) Deploy(ctx context.Context, appName, image, env, version string, config json.RawMessage) (*types.Operation, error) {
	body := map[string]interface{}{
		"image": image,
		"env":   env,
	}
	if version != "" {
		body["version"] = version
	}
	if config != nil {
		body["config"] = config
	}
	var op types.Operation
	err := c.do("POST", "/apps/"+appName+"/deploy", body, &op)
	if err != nil {
		return nil, err
	}
	return &op, nil
}

func (c *Client) ListDeployments(ctx context.Context, appName string) ([]*types.Deployment, error) {
	var deploys []*types.Deployment
	err := c.do("GET", "/apps/"+appName+"/deployments", nil, &deploys)
	if err != nil {
		return nil, err
	}
	return deploys, nil
}

func (c *Client) GetDeployment(ctx context.Context, id string) (*types.Deployment, error) {
	var d types.Deployment
	err := c.do("GET", "/deployments/"+id, nil, &d)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) Rollback(ctx context.Context, deploymentID string) (*types.Operation, error) {
	var op types.Operation
	err := c.do("POST", "/deployments/"+deploymentID+"/rollback", nil, &op)
	if err != nil {
		return nil, err
	}
	return &op, nil
}

func (c *Client) Restart(ctx context.Context, appName, env string) (*types.Operation, error) {
	var op types.Operation
	err := c.do("POST", "/apps/"+appName+"/restart?env="+env, nil, &op)
	if err != nil {
		return nil, err
	}
	return &op, nil
}

func (c *Client) ListEnvironments(ctx context.Context) ([]*types.Environment, error) {
	var envs []*types.Environment
	err := c.do("GET", "/environments", nil, &envs)
	if err != nil {
		return nil, err
	}
	return envs, nil
}

func (c *Client) CreateEnvironment(ctx context.Context, name string) (*types.Environment, error) {
	var env types.Environment
	err := c.do("POST", "/environments", map[string]string{"name": name}, &env)
	if err != nil {
		return nil, err
	}
	return &env, nil
}

func (c *Client) CreateService(ctx context.Context, appName, name string, port int, protocol string, internal bool, domain string) (*types.Service, error) {
	var svc types.Service
	err := c.do("POST", "/apps/"+appName+"/services", map[string]interface{}{
		"name": name, "port": port, "protocol": protocol, "internal": internal, "domain": domain,
	}, &svc)
	if err != nil {
		return nil, err
	}
	return &svc, nil
}

func (c *Client) ListServices(ctx context.Context, appName string) ([]*types.Service, error) {
	var svcs []*types.Service
	err := c.do("GET", "/apps/"+appName+"/services", nil, &svcs)
	if err != nil {
		return nil, err
	}
	return svcs, nil
}

func (c *Client) DeleteService(ctx context.Context, appName, serviceID string) error {
	return c.do("DELETE", "/apps/"+appName+"/services/"+serviceID, nil, nil)
}

func (c *Client) SetSecret(ctx context.Context, appName, env, name, value string) (*types.Secret, error) {
	var sec types.Secret
	err := c.do("POST", "/apps/"+appName+"/secrets", map[string]string{
		"name": name, "value": value, "env": env,
	}, &sec)
	if err != nil {
		return nil, err
	}
	return &sec, nil
}

func (c *Client) ListSecrets(ctx context.Context, appName, env string) ([]*types.Secret, error) {
	var secs []*types.Secret
	err := c.do("GET", "/apps/"+appName+"/secrets?env="+env, nil, &secs)
	if err != nil {
		return nil, err
	}
	return secs, nil
}

func (c *Client) DeleteSecret(ctx context.Context, appName, env, name string) error {
	return c.do("DELETE", "/apps/"+appName+"/secrets/"+name+"?env="+env, nil, nil)
}

func (c *Client) ListOperations(ctx context.Context, appName string) ([]*types.Operation, error) {
	var ops []*types.Operation
	err := c.do("GET", "/apps/"+appName+"/operations", nil, &ops)
	if err != nil {
		return nil, err
	}
	return ops, nil
}

func (c *Client) GetOperation(ctx context.Context, id string) (*types.Operation, error) {
	var op types.Operation
	err := c.do("GET", "/operations/"+id, nil, &op)
	if err != nil {
		return nil, err
	}
	return &op, nil
}

func (c *Client) Logs(ctx context.Context, appName, env string, tail bool) (io.ReadCloser, error) {
	path := fmt.Sprintf("/api/v1/apps/%s/logs?env=%s&tail=%v", appName, env, tail)
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, fmt.Errorf("log error: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c *Client) Health(ctx context.Context) error {
	return c.do("GET", "/health", nil, nil)
}
