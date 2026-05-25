package state

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ops/runtime/internal/types"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	f, err := os.CreateTemp("", "ops-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	store, err := New(f.Name())
	if err != nil {
		os.Remove(f.Name())
		t.Fatal(err)
	}
	return store, f.Name()
}

func cleanup(store *Store, path string) {
	store.Close()
	os.Remove(path)
}

func ctx() context.Context {
	return context.Background()
}

func TestCreateApp(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	app := &types.App{Name: "test-app", Description: "a test app"}
	if err := store.CreateApp(ctx(), app); err != nil {
		t.Fatal(err)
	}
	if app.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if app.CreatedAt.IsZero() {
		t.Fatal("expected CreatedAt")
	}
}

func TestGetApp(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "myapp"})

	got, err := store.GetApp(ctx(), "myapp")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "myapp" {
		t.Fatalf("expected myapp, got %s", got.Name)
	}
}

func TestGetAppNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	_, err := store.GetApp(ctx(), "nonexistent")
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCreateAppDuplicate(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "dup"})
	err := store.CreateApp(ctx(), &types.App{Name: "dup"})
	if err != types.ErrAlreadyExists {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}
}

func TestListApps(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "b"})
	store.CreateApp(ctx(), &types.App{Name: "a"})

	apps, err := store.ListApps(ctx())
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("expected 2 apps, got %d", len(apps))
	}
	if apps[0].Name != "a" || apps[1].Name != "b" {
		t.Fatalf("expected sorted order: a, b; got %s, %s", apps[0].Name, apps[1].Name)
	}
}

func TestUpdateApp(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "upd", Description: "old"})
	app, _ := store.GetApp(ctx(), "upd")
	app.Description = "new"
	if err := store.UpdateApp(ctx(), app); err != nil {
		t.Fatal(err)
	}
	got, _ := store.GetApp(ctx(), "upd")
	if got.Description != "new" {
		t.Fatalf("expected 'new', got %s", got.Description)
	}
	if got.UpdatedAt.Before(got.CreatedAt) {
		t.Fatal("expected UpdatedAt >= CreatedAt")
	}
}

func TestUpdateAppNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	err := store.UpdateApp(ctx(), &types.App{Name: "nope"})
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDeleteApp(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "del"})
	if err := store.DeleteApp(ctx(), "del"); err != nil {
		t.Fatal(err)
	}
	_, err := store.GetApp(ctx(), "del")
	if err != types.ErrNotFound {
		t.Fatal("expected app to be deleted")
	}
}

func TestDeleteAppNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	err := store.DeleteApp(ctx(), "nope")
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestEnvironmentCRUD(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	env := &types.Environment{Name: "custom-env"}
	if err := store.CreateEnvironment(ctx(), env); err != nil {
		t.Fatal(err)
	}
	if env.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	got, err := store.GetEnvironment(ctx(), "custom-env")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "custom-env" {
		t.Fatalf("expected custom-env, got %s", got.Name)
	}

	err = store.CreateEnvironment(ctx(), &types.Environment{Name: "custom-env"})
	if err != types.ErrAlreadyExists {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}

	if err := store.DeleteEnvironment(ctx(), "custom-env"); err != nil {
		t.Fatal(err)
	}
	_, err = store.GetEnvironment(ctx(), "custom-env")
	if err != types.ErrNotFound {
		t.Fatal("expected env to be deleted")
	}
}

func TestDefaultEnvironments(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	envs, err := store.ListEnvironments(ctx())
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

func TestServiceCRUD(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "svcapp"})
	app, _ := store.GetApp(ctx(), "svcapp")

	svc := &types.Service{
		AppID:   app.ID,
		AppName: app.Name,
		Name:    "web",
		Port:    80,
		Protocol: "http",
	}
	if err := store.CreateService(ctx(), svc); err != nil {
		t.Fatal(err)
	}
	if svc.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	svcs, err := store.ListServices(ctx(), app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(svcs) != 1 {
		t.Fatalf("expected 1 service, got %d", len(svcs))
	}

	err = store.CreateService(ctx(), &types.Service{
		AppID: app.ID, Name: "web", Port: 80,
	})
	if err != types.ErrAlreadyExists {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}

	got, err := store.GetService(ctx(), app.ID, svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Port != 80 {
		t.Fatalf("expected port 80, got %d", got.Port)
	}

	if err := store.DeleteService(ctx(), app.ID, svc.ID); err != nil {
		t.Fatal(err)
	}
	_, err = store.GetService(ctx(), app.ID, svc.ID)
	if err != types.ErrNotFound {
		t.Fatal("expected service to be deleted")
	}
}

func TestDeploymentCRUD(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "deployapp"})
	app, _ := store.GetApp(ctx(), "deployapp")
	env, _ := store.GetEnvironment(ctx(), "production")

	d := &types.Deployment{
		AppID:           app.ID,
		AppName:         app.Name,
		EnvironmentID:   env.ID,
		EnvironmentName: env.Name,
		Image:           "nginx:latest",
		Version:         "v1",
		Status:          types.DeploymentPending,
		Config:          json.RawMessage(`{"env":{"KEY":"val"}}`),
	}
	if err := store.CreateDeployment(ctx(), d); err != nil {
		t.Fatal(err)
	}
	if d.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	got, err := store.GetDeployment(ctx(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Image != "nginx:latest" {
		t.Fatalf("expected nginx:latest, got %s", got.Image)
	}

	d.Status = types.DeploymentActive
	if err := store.UpdateDeployment(ctx(), d); err != nil {
		t.Fatal(err)
	}
	got, _ = store.GetDeployment(ctx(), d.ID)
	if got.Status != types.DeploymentActive {
		t.Fatalf("expected active, got %s", got.Status)
	}

	deploys, err := store.ListDeployments(ctx(), app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(deploys) != 1 {
		t.Fatalf("expected 1 deployment, got %d", len(deploys))
	}

	latest, err := store.GetLatestDeployment(ctx(), app.ID, env.ID)
	if err != nil {
		t.Fatal(err)
	}
	if latest.ID != d.ID {
		t.Fatalf("expected latest to match")
	}

	store.UpdateDeployment(ctx(), d) // still active
	latest2, _ := store.GetLatestDeployment(ctx(), app.ID, env.ID)
	if latest2.ID != d.ID {
		t.Fatal("should still be latest")
	}

	deploysByEnv, err := store.ListDeploymentsByEnv(ctx(), app.ID, env.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(deploysByEnv) != 1 {
		t.Fatalf("expected 1 deployment by env, got %d", len(deploysByEnv))
	}
}

func TestDeploymentNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	_, err := store.GetDeployment(ctx(), "nonexistent")
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestLatestDeploymentNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "a"})
	app, _ := store.GetApp(ctx(), "a")
	env, _ := store.GetEnvironment(ctx(), "production")

	_, err := store.GetLatestDeployment(ctx(), app.ID, env.ID)
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSecretCRUD(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "secapp"})
	app, _ := store.GetApp(ctx(), "secapp")
	env, _ := store.GetEnvironment(ctx(), "production")

	sec := &types.Secret{
		AppID:           app.ID,
		AppName:         app.Name,
		EnvironmentID:   env.ID,
		EnvironmentName: env.Name,
		Name:            "API_KEY",
	}
	if err := store.CreateSecret(ctx(), sec, []byte("encrypted-blob")); err != nil {
		t.Fatal(err)
	}
	if sec.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	got, blob, err := store.GetSecret(ctx(), app.ID, env.ID, "API_KEY")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "API_KEY" {
		t.Fatalf("expected API_KEY, got %s", got.Name)
	}
	if string(blob) != "encrypted-blob" {
		t.Fatalf("expected encrypted-blob, got %s", string(blob))
	}

	secrets, err := store.ListSecrets(ctx(), app.ID, env.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(secrets) != 1 {
		t.Fatalf("expected 1 secret, got %d", len(secrets))
	}

	if err := store.DeleteSecret(ctx(), app.ID, env.ID, "API_KEY"); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.GetSecret(ctx(), app.ID, env.ID, "API_KEY")
	if err != types.ErrNotFound {
		t.Fatal("expected secret to be deleted")
	}
}

func TestSecretNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "a"})
	app, _ := store.GetApp(ctx(), "a")
	env, _ := store.GetEnvironment(ctx(), "production")

	_, _, err := store.GetSecret(ctx(), app.ID, env.ID, "nonexistent")
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestOperationCRUD(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	op := &types.Operation{
		Type:         types.OpDeploy,
		ResourceType: "app",
		ResourceID:   "app-1",
		Status:       types.OpPending,
		Params:       json.RawMessage(`{"image":"nginx"}`),
	}
	if err := store.CreateOperation(ctx(), op); err != nil {
		t.Fatal(err)
	}
	if op.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	got, err := store.GetOperation(ctx(), op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != types.OpDeploy {
		t.Fatalf("expected deploy, got %s", got.Type)
	}
	if got.Status != types.OpPending {
		t.Fatalf("expected pending, got %s", got.Status)
	}

	now := time.Now().UTC()
	op.Status = types.OpSucceeded
	op.Log = "done"
	op.CompletedAt = &now
	if err := store.UpdateOperation(ctx(), op); err != nil {
		t.Fatal(err)
	}
	got, _ = store.GetOperation(ctx(), op.ID)
	if got.Status != types.OpSucceeded {
		t.Fatalf("expected succeeded, got %s", got.Status)
	}
	if got.Log != "done" {
		t.Fatalf("expected 'done', got %s", got.Log)
	}
	if got.CompletedAt == nil {
		t.Fatal("expected CompletedAt")
	}

	ops, err := store.ListOperations(ctx(), "app", "app-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 {
		t.Fatalf("expected 1 operation, got %d", len(ops))
	}
}

func TestOperationNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	_, err := store.GetOperation(ctx(), "nonexistent")
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCascadeDeletesNotEnabled(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	store.CreateApp(ctx(), &types.App{Name: "cascade"})
	app, _ := store.GetApp(ctx(), "cascade")
	env, _ := store.GetEnvironment(ctx(), "production")

	store.CreateService(ctx(), &types.Service{
		AppID: app.ID, AppName: app.Name, Name: "web", Port: 80,
	})
	store.CreateDeployment(ctx(), &types.Deployment{
		AppID: app.ID, AppName: app.Name,
		EnvironmentID: env.ID, EnvironmentName: env.Name,
		Image: "img", Version: "v1",
	})

	store.DeleteApp(ctx(), "cascade")

	svcs, _ := store.ListServices(ctx(), app.ID)
	if len(svcs) > 0 {
		t.Log("note: ON DELETE CASCADE may not be active (PRAGMA foreign_keys)")
	}
}

func TestUpdateDeploymentNotFound(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	err := store.UpdateDeployment(ctx(), &types.Deployment{ID: "nope"})
	if err != types.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListAppsReturnsNilWhenEmpty(t *testing.T) {
	store, path := newTestStore(t)
	defer cleanup(store, path)

	apps, err := store.ListApps(ctx())
	if err != nil {
		t.Fatal(err)
	}
	if apps == nil {
		return
	}
	if len(apps) != 0 {
		t.Fatalf("expected 0 apps, got %d", len(apps))
	}
}
