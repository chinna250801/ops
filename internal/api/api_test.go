package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ops/runtime/internal/health"
	"github.com/ops/runtime/internal/ingress"
	runtimelog "github.com/ops/runtime/internal/log"
	"github.com/ops/runtime/internal/runtime"
	"github.com/ops/runtime/internal/secret"
	"github.com/ops/runtime/internal/state"
	"github.com/ops/runtime/internal/types"
	"github.com/ops/runtime/pkg/client"
)

type mockRuntime struct {
	imagesPulled []string
	containers   map[string]*mockContainer
	pullImageErr error
}

type mockContainer struct {
	params   runtime.ContainerParams
	state    string
	listener net.Listener
}

func newMockRuntime() *mockRuntime {
	return &mockRuntime{
		containers: make(map[string]*mockContainer),
	}
}

func (m *mockRuntime) PullImage(ctx context.Context, image string) error {
	m.imagesPulled = append(m.imagesPulled, image)
	return m.pullImageErr
}

func (m *mockRuntime) CreateContainer(ctx context.Context, params runtime.ContainerParams) (string, error) {
	id := "mock-" + params.Name
	mc := &mockContainer{params: params, state: "created"}
	// Start a health check listener for each port
	for _, p := range params.Ports {
		if p.HostPort > 0 {
			l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p.HostPort))
			if err != nil {
				// port might be in use, that's OK for tests
				continue
			}
			mc.listener = l
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})}
			go srv.Serve(l)
		}
	}
	m.containers[id] = mc
	return id, nil
}

func (m *mockRuntime) StartContainer(ctx context.Context, containerID string) error {
	if c, ok := m.containers[containerID]; ok {
		c.state = "running"
	}
	return nil
}

func (m *mockRuntime) StopContainer(ctx context.Context, containerID string) error {
	if c, ok := m.containers[containerID]; ok {
		if c.listener != nil {
			c.listener.Close()
		}
		c.state = "stopped"
	}
	return nil
}

func (m *mockRuntime) RemoveContainer(ctx context.Context, containerID string) error {
	if c, ok := m.containers[containerID]; ok {
		if c.listener != nil {
			c.listener.Close()
		}
	}
	delete(m.containers, containerID)
	return nil
}

func (m *mockRuntime) ContainerLogs(ctx context.Context, containerID string, tail bool) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("test log line\n")), nil
}

func (m *mockRuntime) ContainerState(ctx context.Context, containerID string) (*runtime.ContainerStateInfo, error) {
	return &runtime.ContainerStateInfo{Running: true, Status: "running"}, nil
}

type mockIngress struct {
	routes map[string]string
}

func newMockIngress() *mockIngress {
	return &mockIngress{routes: make(map[string]string)}
}

func (m *mockIngress) AddRoute(ctx context.Context, svc *types.Service, target string) error {
	m.routes[svc.ID] = target
	return nil
}

func (m *mockIngress) RemoveRoute(ctx context.Context, serviceID string) error {
	delete(m.routes, serviceID)
	return nil
}

func (m *mockIngress) ListRoutes(ctx context.Context) ([]ingress.Route, error) {
	return nil, nil
}

func setupTestServer(t *testing.T) (*client.Client, *state.Store, *mockRuntime, *mockIngress, func()) {
	t.Helper()

	dir, err := os.MkdirTemp("", "ops-api-test-*")
	if err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(dir, "test.db")
	keyPath := filepath.Join(dir, "secret.key")

	store, err := state.New(dbPath)
	if err != nil {
		os.RemoveAll(dir)
		t.Fatal(err)
	}

	rt := newMockRuntime()
	ing := newMockIngress()

	secretMgr, err := secret.NewManager(store, keyPath)
	if err != nil {
		store.Close()
		os.RemoveAll(dir)
		t.Fatal(err)
	}

	healthChecker := health.NewChecker()
	logCollector := runtimelog.NewCollector(rt)

	srv := New(store, rt, ing, secretMgr, healthChecker, logCollector, ":0")
	httpSrv := httptest.NewServer(srv.Handler())

	cl := client.New(strings.TrimPrefix(httpSrv.URL, "http://"))

	cleanup := func() {
		httpSrv.Close()
		store.Close()
		os.RemoveAll(dir)
	}

	return cl, store, rt, ing, cleanup
}

func waitForOpByID(t *testing.T, cl *client.Client, opID string, timeout time.Duration) *types.Operation {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		op, err := cl.GetOperation(context.Background(), opID)
		if err != nil {
			t.Fatalf("get operation %s: %v", opID, err)
		}
		if op.Status == types.OpSucceeded || op.Status == types.OpFailed {
			return op
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for operation %s after %v", opID, timeout)
	return nil
}

func TestHealthEndpoint(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	if err := cl.Health(context.Background()); err != nil {
		t.Fatalf("health check failed: %v", err)
	}
}

func TestCreateApp(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	app, err := cl.CreateApp(context.Background(), "myapp", "test app")
	if err != nil {
		t.Fatal(err)
	}
	if app.Name != "myapp" {
		t.Fatalf("expected myapp, got %s", app.Name)
	}
	if app.ID == "" {
		t.Fatal("expected non-empty ID")
	}
}

func TestCreateAppDuplicate(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	cl.CreateApp(context.Background(), "dup", "")
	_, err := cl.CreateApp(context.Background(), "dup", "")
	if err == nil {
		t.Fatal("expected error for duplicate app")
	}
}

func TestListApps(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	cl.CreateApp(context.Background(), "app1", "")
	cl.CreateApp(context.Background(), "app2", "")

	apps, err := cl.ListApps(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("expected 2 apps, got %d", len(apps))
	}
}

func TestGetApp(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	cl.CreateApp(context.Background(), "gettest", "desc")
	app, err := cl.GetApp(context.Background(), "gettest")
	if err != nil {
		t.Fatal(err)
	}
	if app.Description != "desc" {
		t.Fatalf("expected desc, got %s", app.Description)
	}
}

func TestGetAppNotFound(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	_, err := cl.GetApp(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent app")
	}
}

func TestDeleteApp(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	cl.CreateApp(context.Background(), "delme", "")
	if err := cl.DeleteApp(context.Background(), "delme"); err != nil {
		t.Fatal(err)
	}
	_, err := cl.GetApp(context.Background(), "delme")
	if err == nil {
		t.Fatal("expected app to be deleted")
	}
}

func TestFullLifecycle(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "lifecycle", "")

	// Deploy v1
	v1Op, err := cl.Deploy(ctx, "lifecycle", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	v1Op = waitForOpByID(t, cl, v1Op.ID, 10*time.Second)
	if v1Op.Status != types.OpSucceeded {
		t.Fatalf("v1 deploy failed: %s", v1Op.Log)
	}

	if len(rt.imagesPulled) != 1 || rt.imagesPulled[0] != "nginx:alpine" {
		t.Fatalf("expected nginx:alpine to be pulled, got %v", rt.imagesPulled)
	}

	deploys, err := cl.ListDeployments(ctx, "lifecycle")
	if err != nil {
		t.Fatal(err)
	}
	if len(deploys) != 1 {
		t.Fatalf("expected 1 deployment, got %d", len(deploys))
	}
	if deploys[0].Status != types.DeploymentActive {
		t.Fatalf("expected active, got %s", deploys[0].Status)
	}
	if deploys[0].Version != "v1" {
		t.Fatalf("expected v1, got %s", deploys[0].Version)
	}

	// Track v1 container count
	v1ContainerCount := len(rt.containers)
	if v1ContainerCount != 1 {
		t.Fatalf("expected 1 container after v1 deploy, got %d", v1ContainerCount)
	}

	// Deploy v2
	v2Op, err := cl.Deploy(ctx, "lifecycle", "nginx:latest", "production", "v2", nil)
	if err != nil {
		t.Fatal(err)
	}
	v2Op = waitForOpByID(t, cl, v2Op.ID, 10*time.Second)
	if v2Op.Status != types.OpSucceeded {
		t.Fatalf("v2 deploy failed: %s", v2Op.Log)
	}

	// Check v1 rolled back
	deploys, _ = cl.ListDeployments(ctx, "lifecycle")
	foundV1RolledBack := false
	foundV2Active := false
	for _, d := range deploys {
		if d.Version == "v1" && d.Status == types.DeploymentRolledBack {
			foundV1RolledBack = true
		}
		if d.Version == "v2" && d.Status == types.DeploymentActive {
			foundV2Active = true
		}
	}
	if !foundV1RolledBack {
		t.Fatal("expected v1 to be rolled back")
	}
	if !foundV2Active {
		t.Fatal("expected v2 to be active")
	}

	// Check container env for v2
	foundV2Container := false
	for _, c := range rt.containers {
		if c.params.Env["OPS_VERSION"] == "v2" {
			foundV2Container = true
			if c.state != "running" {
				t.Fatalf("expected v2 container to be running, got %s", c.state)
			}
		}
	}
	if !foundV2Container {
		t.Fatal("expected a v2 container")
	}

	var targetDeployID string
	for _, d := range deploys {
		if d.Version == "v1" {
			targetDeployID = d.ID
			break
		}
	}
	if targetDeployID == "" {
		t.Fatal("could not find v1 deployment for rollback")
	}
	rollbackOp, err := cl.Rollback(ctx, targetDeployID)
	if err != nil {
		t.Fatal(err)
	}
	rollbackOp = waitForOpByID(t, cl, rollbackOp.ID, 10*time.Second)
	if rollbackOp.Status != types.OpSucceeded {
		t.Fatalf("rollback failed: %s", rollbackOp.Log)
	}

	deploys, _ = cl.ListDeployments(ctx, "lifecycle")
	var rbDeploy *types.Deployment
	for _, d := range deploys {
		if d.RollbackFromID != "" {
			rbDeploy = d
			break
		}
	}
	if rbDeploy == nil {
		t.Fatal("expected rollback to have RollbackFromID")
	}
	if rbDeploy.Image != "nginx:alpine" {
		t.Fatalf("expected rollback image nginx:alpine, got %s", rbDeploy.Image)
	}

}

func TestDeployFail(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "failtest", "")

	rt.pullImageErr = io.ErrUnexpectedEOF

	op, err := cl.Deploy(ctx, "failtest", "bad:image", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}

	op = waitForOpByID(t, cl, op.ID, 10*time.Second)
	if op.Status != types.OpFailed {
		t.Fatalf("expected failed, got %s", op.Status)
	}
}

func TestDeployWithConfig(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "cfgtest", "")

	config := json.RawMessage(`{"env":{"CUSTOM_VAR":"hello"},"command":["echo","hello"]}`)
	op, err := cl.Deploy(ctx, "cfgtest", "busybox", "production", "v1", config)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 10*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	for _, c := range rt.containers {
		if c.params.Env["CUSTOM_VAR"] != "hello" {
			t.Fatalf("expected CUSTOM_VAR=hello, got %s", c.params.Env["CUSTOM_VAR"])
		}
		if len(c.params.Command) != 2 || c.params.Command[0] != "echo" {
			t.Fatalf("expected command [echo hello], got %v", c.params.Command)
		}
	}
}

func TestDeployToStaging(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "envtest", "")

	op, err := cl.Deploy(ctx, "envtest", "nginx:alpine", "staging", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 10*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	for _, c := range rt.containers {
		if c.params.Env["OPS_ENV"] != "staging" {
			t.Fatalf("expected OPS_ENV=staging, got %s", c.params.Env["OPS_ENV"])
		}
	}
}

func TestDeployWithoutPorts(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "noport", "")

	op, err := cl.Deploy(ctx, "noport", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 10*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}
}

func TestListDeploymentsEmpty(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "emptytest", "")

	deploys, err := cl.ListDeployments(ctx, "emptytest")
	if err != nil {
		t.Fatal(err)
	}
	if len(deploys) != 0 {
		t.Fatalf("expected 0 deployments, got %d", len(deploys))
	}
}

func TestServiceCRUD(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "svcapp", "")

	svc, err := cl.CreateService(ctx, "svcapp", "web", 80, "http", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if svc.Name != "web" {
		t.Fatalf("expected web, got %s", svc.Name)
	}
	if svc.Port != 80 {
		t.Fatalf("expected port 80, got %d", svc.Port)
	}

	svcs, err := cl.ListServices(ctx, "svcapp")
	if err != nil {
		t.Fatal(err)
	}
	if len(svcs) != 1 {
		t.Fatalf("expected 1 service, got %d", len(svcs))
	}

	if err := cl.DeleteService(ctx, "svcapp", svc.ID); err != nil {
		t.Fatal(err)
	}
	svcs, _ = cl.ListServices(ctx, "svcapp")
	if len(svcs) != 0 {
		t.Fatalf("expected 0 services after delete, got %d", len(svcs))
	}
}

func TestServiceWithDomain(t *testing.T) {
	cl, _, _, ing, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "domainapp", "")

	svc, err := cl.CreateService(ctx, "domainapp", "api", 15000, "http", false, "api.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if svc.Domain != "api.example.com" {
		t.Fatalf("expected api.example.com, got %s", svc.Domain)
	}

	op, err := cl.Deploy(ctx, "domainapp", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 15*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	if len(ing.routes) != 1 {
		t.Fatalf("expected 1 ingress route, got %d", len(ing.routes))
	}
}

func TestInternalService(t *testing.T) {
	cl, _, _, ing, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "intapp", "")

	svc, err := cl.CreateService(ctx, "intapp", "db", 15001, "tcp", true, "")
	if err != nil {
		t.Fatal(err)
	}
	if !svc.Internal {
		t.Fatal("expected internal service")
	}

	op, err := cl.Deploy(ctx, "intapp", "postgres:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 15*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	if len(ing.routes) != 0 {
		t.Fatalf("expected 0 ingress routes for internal service, got %d", len(ing.routes))
	}
}

func TestMultipleServicesOnDeploy(t *testing.T) {
	cl, _, rt, ing, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "multiapp", "")

	cl.CreateService(ctx, "multiapp", "web", 15002, "http", false, "")
	cl.CreateService(ctx, "multiapp", "api", 15003, "http", false, "")

	op, err := cl.Deploy(ctx, "multiapp", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 15*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	for _, c := range rt.containers {
		if len(c.params.Ports) != 2 {
			t.Fatalf("expected 2 port mappings, got %d", len(c.params.Ports))
		}
	}
	if len(ing.routes) != 2 {
		t.Fatalf("expected 2 ingress routes, got %d", len(ing.routes))
	}
}

func TestSecretCRUD(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "secapp", "")

	sec, err := cl.SetSecret(ctx, "secapp", "production", "DB_PASSWORD", "supersecret")
	if err != nil {
		t.Fatal(err)
	}
	if sec.Name != "DB_PASSWORD" {
		t.Fatalf("expected DB_PASSWORD, got %s", sec.Name)
	}

	secrets, err := cl.ListSecrets(ctx, "secapp", "production")
	if err != nil {
		t.Fatal(err)
	}
	if len(secrets) != 1 {
		t.Fatalf("expected 1 secret, got %d", len(secrets))
	}

	if err := cl.DeleteSecret(ctx, "secapp", "production", "DB_PASSWORD"); err != nil {
		t.Fatal(err)
	}
	secrets, _ = cl.ListSecrets(ctx, "secapp", "production")
	if len(secrets) != 0 {
		t.Fatalf("expected 0 secrets after delete, got %d", len(secrets))
	}
}

func TestSecretsInjectedIntoContainer(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "secretapp", "")

	cl.SetSecret(ctx, "secretapp", "production", "API_KEY", "my-secret-key")

	op, err := cl.Deploy(ctx, "secretapp", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 10*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	for _, c := range rt.containers {
		if c.params.Env["API_KEY"] != "my-secret-key" {
			t.Fatalf("expected API_KEY=my-secret-key, got %s", c.params.Env["API_KEY"])
		}
	}
}

func TestEnvironmentScopedSecrets(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "scopedapp", "")

	cl.SetSecret(ctx, "scopedapp", "production", "KEY", "prod-value")
	cl.SetSecret(ctx, "scopedapp", "staging", "KEY", "staging-value")

	op, err := cl.Deploy(ctx, "scopedapp", "nginx:alpine", "staging", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 10*time.Second)
	if op.Status != types.OpSucceeded {
		t.Fatalf("deploy failed: %s", op.Log)
	}

	for _, c := range rt.containers {
		if c.params.Env["KEY"] != "staging-value" {
			t.Fatalf("expected staging-value, got %s", c.params.Env["KEY"])
		}
	}
}

func TestOperationsList(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "opapp", "")

	op, err := cl.Deploy(ctx, "opapp", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	op = waitForOpByID(t, cl, op.ID, 10*time.Second)

	ops, err := cl.ListOperations(ctx, "opapp")
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 {
		t.Fatalf("expected 1 operation, got %d", len(ops))
	}
	if ops[0].Type != types.OpDeploy {
		t.Fatalf("expected deploy op, got %s", ops[0].Type)
	}
}

func TestRestartWithoutDeployment(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "restartapp", "")

	_, err := cl.Restart(ctx, "restartapp", "production")
	if err == nil {
		t.Fatal("expected error when no active deployment")
	}
}

func TestRestart(t *testing.T) {
	cl, _, rt, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "restartapp", "")

	op, err := cl.Deploy(ctx, "restartapp", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForOpByID(t, cl, op.ID, 10*time.Second)

	foundV1 := false
	for _, c := range rt.containers {
		if c.params.Env["OPS_VERSION"] == "v1" {
			foundV1 = true
		}
	}
	if !foundV1 {
		t.Fatal("expected v1 container before restart")
	}

	restartOp, err := cl.Restart(ctx, "restartapp", "production")
	if err != nil {
		t.Fatal(err)
	}
	waitForOpByID(t, cl, restartOp.ID, 10*time.Second)

	foundRestart := false
	for _, c := range rt.containers {
		if c.params.Env["OPS_VERSION"] == "v1-restart" {
			foundRestart = true
		}
	}
	if !foundRestart {
		t.Fatal("expected a container with version v1-restart after restart")
	}
}

func TestLogs(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()
	cl.CreateApp(ctx, "logapp", "")

	op, err := cl.Deploy(ctx, "logapp", "nginx:alpine", "production", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForOpByID(t, cl, op.ID, 10*time.Second)

	reader, err := cl.Logs(ctx, "logapp", "production", true)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Log("log output was empty (expected with mock runtime)")
	}
}

func TestCreateEnvironment(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	ctx := context.Background()

	env, err := cl.CreateEnvironment(ctx, "review-123")
	if err != nil {
		t.Fatal(err)
	}
	if env.Name != "review-123" {
		t.Fatalf("expected review-123, got %s", env.Name)
	}

	envs, err := cl.ListEnvironments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range envs {
		if e.Name == "review-123" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected review-123 in environment list")
	}
}

func TestDefaultEnvironments(t *testing.T) {
	cl, _, _, _, cleanup := setupTestServer(t)
	defer cleanup()

	envs, err := cl.ListEnvironments(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	names := make(map[string]bool)
	for _, e := range envs {
		names[e.Name] = true
	}
	for _, want := range []string{"production", "staging", "development"} {
		if !names[want] {
			t.Fatalf("missing default environment: %s", want)
		}
	}
}
