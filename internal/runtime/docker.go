package runtime

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

type DockerRuntime struct {
	cli *client.Client
}

func NewDocker() (*DockerRuntime, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	return &DockerRuntime{cli: cli}, nil
}

func (d *DockerRuntime) PullImage(ctx context.Context, img string) error {
	opts := image.PullOptions{}
	reader, err := d.cli.ImagePull(ctx, img, opts)
	if err != nil {
		return fmt.Errorf("pull image %s: %w", img, err)
	}
	defer reader.Close()
	io.Copy(io.Discard, reader)
	return nil
}

func (d *DockerRuntime) CreateContainer(ctx context.Context, params ContainerParams) (string, error) {
	portSet := nat.PortSet{}
	portMap := nat.PortMap{}
	for _, p := range params.Ports {
		proto := "tcp"
		if p.Protocol != "" {
			proto = p.Protocol
		}
		port := nat.Port(fmt.Sprintf("%d/%s", p.ContainerPort, proto))
		portSet[port] = struct{}{}
		portMap[port] = []nat.PortBinding{
			{HostIP: "0.0.0.0", HostPort: fmt.Sprintf("%d", p.HostPort)},
		}
	}

	env := make([]string, 0, len(params.Env))
	for k, v := range params.Env {
		env = append(env, k+"="+v)
	}

	hostConfig := &container.HostConfig{
		PortBindings: portMap,
		AutoRemove:   false,
	}
	if params.Memory > 0 {
		hostConfig.Resources.Memory = params.Memory
	}
	if params.CPU > 0 {
		hostConfig.Resources.NanoCPUs = params.CPU * 1e9
	}

	cfg := &container.Config{
		Image:        params.Image,
		Env:          env,
		ExposedPorts: portSet,
		Cmd:          params.Command,
		Labels:       params.Labels,
	}

	resp, err := d.cli.ContainerCreate(ctx, cfg, hostConfig, nil, nil, params.Name)
	if err != nil {
		return "", fmt.Errorf("create container: %w", err)
	}
	return resp.ID, nil
}

func (d *DockerRuntime) StartContainer(ctx context.Context, containerID string) error {
	return d.cli.ContainerStart(ctx, containerID, container.StartOptions{})
}

func (d *DockerRuntime) StopContainer(ctx context.Context, containerID string) error {
	timeout := 30
	return d.cli.ContainerStop(ctx, containerID, container.StopOptions{Timeout: &timeout})
}

func (d *DockerRuntime) RemoveContainer(ctx context.Context, containerID string) error {
	return d.cli.ContainerRemove(ctx, containerID, container.RemoveOptions{Force: true})
}

func (d *DockerRuntime) ContainerLogs(ctx context.Context, containerID string, tail bool) (io.ReadCloser, error) {
	tailStr := "all"
	follow := true
	if tail {
		tailStr = "10"
		follow = false
	}
	return d.cli.ContainerLogs(ctx, containerID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     follow,
		Tail:       tailStr,
	})
}

func (d *DockerRuntime) ContainerState(ctx context.Context, containerID string) (*ContainerStateInfo, error) {
	resp, err := d.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return nil, fmt.Errorf("inspect container: %w", err)
	}
	return &ContainerStateInfo{
		Running:  resp.State.Running,
		Status:   resp.State.Status,
		ExitCode: resp.State.ExitCode,
		Error:    resp.State.Error,
	}, nil
}

func NewDockerFromEnv() (*DockerRuntime, error) {
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		return NewDocker()
	}
	cli, err := client.NewClientWithOpts(
		client.WithHost(host),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	return &DockerRuntime{cli: cli}, nil
}

var _ Runtime = (*DockerRuntime)(nil)
