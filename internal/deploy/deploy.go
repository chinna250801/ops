package deploy

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/ops/runtime/internal/health"
	"github.com/ops/runtime/internal/ingress"
	runtimelib "github.com/ops/runtime/internal/log"
	"github.com/ops/runtime/internal/runtime"
	"github.com/ops/runtime/internal/secret"
	"github.com/ops/runtime/internal/state"
	"github.com/ops/runtime/internal/types"
)

type Deployer struct {
	store         *state.Store
	runtime       runtime.Runtime
	ingress       ingress.Ingress
	healthChecker *health.Checker
	secretManager *secret.Manager
	logCollector  *runtimelib.Collector
	ctx           context.Context
}

func New(store *state.Store, rt runtime.Runtime, ing ingress.Ingress, hc *health.Checker, sec *secret.Manager, lc *runtimelib.Collector, ctx context.Context) *Deployer {
	return &Deployer{
		store:         store,
		runtime:       rt,
		ingress:       ing,
		healthChecker: hc,
		secretManager: sec,
		logCollector:  lc,
		ctx:           ctx,
	}
}

func (d *Deployer) Deploy(ctx context.Context, app *types.App, env *types.Environment, image, version string, config json.RawMessage) (*types.Operation, error) {
	if version == "" {
		version = fmt.Sprintf("v%d", time.Now().Unix())
	}

	deployment := &types.Deployment{
		AppID:           app.ID,
		AppName:         app.Name,
		EnvironmentID:   env.ID,
		EnvironmentName: env.Name,
		Image:           image,
		Version:         version,
		Status:          types.DeploymentPending,
		Config:          config,
	}

	params, _ := json.Marshal(types.DeployParams{
		Image:   image,
		Version: version,
		Env:     env.Name,
	})

	op := &types.Operation{
		Type:         types.OpDeploy,
		ResourceType: "app",
		ResourceID:   app.ID,
		Status:       types.OpPending,
		Params:       params,
	}

	if err := d.store.CreateDeployment(ctx, deployment); err != nil {
		return nil, fmt.Errorf("create deployment: %w", err)
	}

	if err := d.store.CreateOperation(ctx, op); err != nil {
		return nil, fmt.Errorf("create operation: %w", err)
	}

	go d.executeDeploy(d.ctx, deployment, op)
	return op, nil
}

func (d *Deployer) Rollback(ctx context.Context, targetDeployment *types.Deployment) (*types.Operation, error) {
	app, err := d.store.GetApp(ctx, targetDeployment.AppName)
	if err != nil {
		return nil, fmt.Errorf("get app: %w", err)
	}

	env, err := d.store.GetEnvironment(ctx, targetDeployment.EnvironmentName)
	if err != nil {
		return nil, fmt.Errorf("get environment: %w", err)
	}

	if targetDeployment.Status != types.DeploymentActive && targetDeployment.Status != types.DeploymentRolledBack {
		return nil, fmt.Errorf("can only rollback to active or previously rolled back deployments")
	}

	deployment := &types.Deployment{
		AppID:           app.ID,
		AppName:         app.Name,
		EnvironmentID:   env.ID,
		EnvironmentName: env.Name,
		Image:           targetDeployment.Image,
		Version:         targetDeployment.Version + "-rollback",
		Status:          types.DeploymentPending,
		RollbackFromID:  targetDeployment.ID,
	}

	params, _ := json.Marshal(types.RollbackParams{
		DeploymentID: targetDeployment.ID,
	})

	op := &types.Operation{
		Type:         types.OpRollback,
		ResourceType: "app",
		ResourceID:   app.ID,
		Status:       types.OpPending,
		Params:       params,
	}

	if err := d.store.CreateDeployment(ctx, deployment); err != nil {
		return nil, fmt.Errorf("create rollback deployment: %w", err)
	}

	if err := d.store.CreateOperation(ctx, op); err != nil {
		return nil, fmt.Errorf("create rollback operation: %w", err)
	}

	go d.executeDeploy(d.ctx, deployment, op)
	return op, nil
}

func (d *Deployer) Restart(ctx context.Context, app *types.App, env *types.Environment) (*types.Operation, error) {
	current, err := d.store.GetLatestDeployment(ctx, app.ID, env.ID)
	if err != nil {
		return nil, fmt.Errorf("no active deployment to restart: %w", err)
	}

	deployment := &types.Deployment{
		AppID:           app.ID,
		AppName:         app.Name,
		EnvironmentID:   env.ID,
		EnvironmentName: env.Name,
		Image:           current.Image,
		Version:         current.Version + "-restart",
		Status:          types.DeploymentPending,
	}

	op := &types.Operation{
		Type:         types.OpRestart,
		ResourceType: "app",
		ResourceID:   app.ID,
		Status:       types.OpPending,
	}

	if err := d.store.CreateDeployment(ctx, deployment); err != nil {
		return nil, fmt.Errorf("create restart deployment: %w", err)
	}

	if err := d.store.CreateOperation(ctx, op); err != nil {
		return nil, fmt.Errorf("create restart operation: %w", err)
	}

	go d.executeDeploy(d.ctx, deployment, op)
	return op, nil
}

func (d *Deployer) executeDeploy(ctx context.Context, deployment *types.Deployment, op *types.Operation) {
	log.Printf("[deploy:%s] starting deployment for %s (image: %s)", deployment.ID[:8], deployment.AppName, deployment.Image)

	op.Status = types.OpRunning
	if err := d.store.UpdateOperation(ctx, op); err != nil {
		log.Printf("[deploy:%s] update op error: %v", deployment.ID[:8], err)
	}

	deployment.Status = types.DeploymentBuilding
	now := time.Now().UTC()
	deployment.StartedAt = &now
	if err := d.store.UpdateDeployment(ctx, deployment); err != nil {
		log.Printf("[deploy:%s] update deploy error: %v", deployment.ID[:8], err)
	}

	if err := d.runtime.PullImage(ctx, deployment.Image); err != nil {
		d.failDeployment(ctx, deployment, op, fmt.Sprintf("pull image: %v", err))
		return
	}

	deployment.Status = types.Deploying
	d.store.UpdateDeployment(ctx, deployment)

	app, _ := d.store.GetApp(ctx, deployment.AppName)
	env, _ := d.store.GetEnvironment(ctx, deployment.EnvironmentName)

	envVars := map[string]string{
		"OPS_APP":       deployment.AppName,
		"OPS_ENV":       deployment.EnvironmentName,
		"OPS_DEPLOY_ID": deployment.ID,
		"OPS_VERSION":   deployment.Version,
	}

	if app != nil && env != nil {
		secrets, err := d.secretManager.ResolveForApp(ctx, app.ID, env.ID)
		if err == nil {
			for k, v := range secrets {
				envVars[k] = v
			}
		}
	}

	var deployConfig types.DeployConfig
	if len(deployment.Config) > 0 {
		json.Unmarshal(deployment.Config, &deployConfig)
	}
	for k, v := range deployConfig.Env {
		envVars[k] = v
	}

	services, _ := d.store.ListServices(ctx, deployment.AppID)
	var ports []runtime.PortMapping
	for _, svc := range services {
		proto := svc.Protocol
		if proto == "" || proto == "http" || proto == "https" || proto == "grpc" {
			proto = "tcp"
		}
		ports = append(ports, runtime.PortMapping{
			HostPort:      svc.Port,
			ContainerPort: svc.Port,
			Protocol:      proto,
		})
	}

	oldDeployment, _ := d.store.GetLatestDeployment(ctx, deployment.AppID, deployment.EnvironmentID)
	if oldDeployment != nil && oldDeployment.ContainerID != "" {
		log.Printf("[deploy:%s] stopping old container %s", deployment.ID[:8], oldDeployment.ContainerID[:12])
		d.runtime.StopContainer(ctx, oldDeployment.ContainerID)
		d.runtime.RemoveContainer(ctx, oldDeployment.ContainerID)
		oldDeployment.Status = types.DeploymentRolledBack
		t := time.Now().UTC()
		oldDeployment.CompletedAt = &t
		d.store.UpdateDeployment(ctx, oldDeployment)
		log.Printf("[deploy:%s] old container %s stopped and removed", deployment.ID[:8], oldDeployment.ContainerID[:12])
	}

	containerName := fmt.Sprintf("ops-%s-%s-%s", deployment.AppName, deployment.EnvironmentName, deployment.ID[:8])

	var mem int64
	var cpu int64
	if deployConfig.Resources != nil {
		mem = deployConfig.Resources.Memory
		cpu = deployConfig.Resources.CPU
	}

	containerID, err := d.runtime.CreateContainer(ctx, runtime.ContainerParams{
		Image:   deployment.Image,
		Name:    containerName,
		Env:     envVars,
		Ports:   ports,
		Labels:  map[string]string{
			"ops.app":        deployment.AppName,
			"ops.env":        deployment.EnvironmentName,
			"ops.deployment": deployment.ID,
			"ops.managed":    "true",
		},
		Command: deployConfig.Command,
		Memory:  mem,
		CPU:     cpu,
	})
	if err != nil {
		d.failDeployment(ctx, deployment, op, fmt.Sprintf("create container: %v", err))
		return
	}

	deployment.ContainerID = containerID
	d.store.UpdateDeployment(ctx, deployment)

	if err := d.runtime.StartContainer(ctx, containerID); err != nil {
		d.failDeployment(ctx, deployment, op, fmt.Sprintf("start container: %v", err))
		return
	}

	log.Printf("[deploy:%s] container %s started", deployment.ID[:8], containerID[:12])

	healthCheck := deployConfig.HealthCheck
	if healthCheck == nil {
		healthCheck = &types.HealthCheck{
			Type:     "http",
			Path:     "/health",
			Interval: 10,
			Timeout:  5,
			Retries:  3,
		}
	}

	healthTimeout := time.Duration(healthCheck.Retries*healthCheck.Interval) * time.Second
	if healthTimeout < 30*time.Second {
		healthTimeout = 30 * time.Second
	}

	hostPort := 0
	if len(ports) > 0 {
		hostPort = ports[0].HostPort
	}

	if hostPort > 0 {
		healthErr := d.healthChecker.WaitForHealthy(ctx, "localhost", hostPort, healthCheck.Path, healthTimeout)
		if healthErr != nil {
			d.runtime.StopContainer(ctx, containerID)
			d.failDeployment(ctx, deployment, op, fmt.Sprintf("health check: %v", healthErr))
			return
		}
		log.Printf("[deploy:%s] health check passed", deployment.ID[:8])
	}

	for _, svc := range services {
		if svc.Internal {
			continue
		}
		target := fmt.Sprintf("localhost:%d", svc.Port)
		if err := d.ingress.AddRoute(ctx, svc, target); err != nil {
			log.Printf("[deploy:%s] ingress warning: %v", deployment.ID[:8], err)
		}
	}

	deployment.Status = types.DeploymentActive
	now = time.Now().UTC()
	deployment.CompletedAt = &now
	if err := d.store.UpdateDeployment(ctx, deployment); err != nil {
		log.Printf("[deploy:%s] update deploy error: %v", deployment.ID[:8], err)
	}

	op.Status = types.OpSucceeded
	op.CompletedAt = &now
	op.Log = "Deployment " + deployment.ID[:8] + " of " + deployment.AppName + " (" + deployment.EnvironmentName + ") completed successfully\nContainer: " + containerID[:12] + "\nImage: " + deployment.Image
	d.store.UpdateOperation(ctx, op)

	log.Printf("[deploy:%s] deployment active", deployment.ID[:8])
}

func (d *Deployer) failDeployment(ctx context.Context, deployment *types.Deployment, op *types.Operation, reason string) {
	log.Printf("[deploy:%s] FAILED: %s", deployment.ID[:8], reason)

	deployment.Status = types.DeploymentFailed
	now := time.Now().UTC()
	deployment.CompletedAt = &now
	d.store.UpdateDeployment(ctx, deployment)

	op.Status = types.OpFailed
	op.CompletedAt = &now
	op.Log = fmt.Sprintf("Deployment %s failed: %s", deployment.ID[:8], reason)
	op.Log = truncateString(op.Log, 10000)
	d.store.UpdateOperation(ctx, op)
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func (d *Deployer) ListDeployments(ctx context.Context, appID string) ([]*types.Deployment, error) {
	return d.store.ListDeployments(ctx, appID)
}


