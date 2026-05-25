package log

import (
	"bufio"
	"context"
	"io"

	"github.com/ops/runtime/internal/runtime"
	"github.com/docker/docker/pkg/stdcopy"
)

type Collector struct {
	runtime runtime.Runtime
}

func NewCollector(rt runtime.Runtime) *Collector {
	return &Collector{runtime: rt}
}

func (c *Collector) Stream(ctx context.Context, containerID string, tail bool) (<-chan string, error) {
	reader, err := c.runtime.ContainerLogs(ctx, containerID, tail)
	if err != nil {
		return nil, err
	}

	ch := make(chan string, 100)

	go func() {
		defer close(ch)
		defer reader.Close()

		done := make(chan struct{})
		defer close(done)

		pr, pw := io.Pipe()

		go func() {
			stdcopy.StdCopy(pw, pw, reader)
			pw.Close()
		}()

		scanner := bufio.NewScanner(pr)
		for scanner.Scan() {
			select {
			case ch <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()

	return ch, nil
}

func (c *Collector) Lines(ctx context.Context, containerID string, n int) ([]string, error) {
	reader, err := c.runtime.ContainerLogs(ctx, containerID, false)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	pr, pw := io.Pipe()
	go func() {
		stdcopy.StdCopy(pw, pw, reader)
		pw.Close()
	}()

	var lines []string
	scanner := bufio.NewScanner(pr)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if len(lines) >= n {
			break
		}
		select {
		case <-ctx.Done():
			return lines, ctx.Err()
		default:
		}
	}

	if len(lines) > n && n > 0 {
		lines = lines[len(lines)-n:]
	}

	return lines, scanner.Err()
}
