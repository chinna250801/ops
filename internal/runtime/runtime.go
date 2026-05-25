package runtime

import (
	"context"
	"io"
)

type Runtime interface {
	PullImage(ctx context.Context, image string) error

	CreateContainer(ctx context.Context, params ContainerParams) (string, error)

	StartContainer(ctx context.Context, containerID string) error

	StopContainer(ctx context.Context, containerID string) error

	RemoveContainer(ctx context.Context, containerID string) error

	ContainerLogs(ctx context.Context, containerID string, tail bool) (io.ReadCloser, error)

	ContainerState(ctx context.Context, containerID string) (*ContainerStateInfo, error)
}

type ContainerParams struct {
	Image   string
	Name    string
	Env     map[string]string
	Ports   []PortMapping
	Labels  map[string]string
	Network string
	Command []string
	Memory  int64
	CPU     int64
}

type PortMapping struct {
	HostPort      int
	ContainerPort int
	Protocol      string
}

type ContainerStateInfo struct {
	Running  bool
	Status   string
	ExitCode int
	Error    string
}
