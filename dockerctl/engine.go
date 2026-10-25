package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

// item is the tool's own, SDK-independent view of a container.
type item struct {
	ID     string
	Name   string
	Image  string
	State  string // running, exited, paused, ...
	Status string // human text, e.g. "Up 2 hours"
	Ports  string
}

// engine is the small surface of Docker the tool needs.
// The real implementation uses the Docker SDK; tests use a fake.
type engine interface {
	Info(ctx context.Context) (string, error)
	List(ctx context.Context, all bool) ([]item, error)
	Restart(ctx context.Context, id string, timeoutSec int) error
	Running(ctx context.Context, id string) (bool, error)
}

type dockerEngine struct {
	cli *client.Client
}

func newDockerEngine() (*dockerEngine, error) {
	// FromEnv honours DOCKER_HOST, DOCKER_TLS_VERIFY, DOCKER_CERT_PATH, ...
	// API version negotiation lets one binary talk to older/newer daemons.
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &dockerEngine{cli: cli}, nil
}

func (e *dockerEngine) Close() error { return e.cli.Close() }

func (e *dockerEngine) Info(ctx context.Context) (string, error) {
	v, err := e.cli.ServerVersion(ctx)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Docker Engine %s (API %s, %s/%s)", v.Version, v.APIVersion, v.Os, v.Arch), nil
}

func (e *dockerEngine) List(ctx context.Context, all bool) ([]item, error) {
	list, err := e.cli.ContainerList(ctx, container.ListOptions{All: all})
	if err != nil {
		return nil, err
	}
	out := make([]item, 0, len(list))
	for _, c := range list {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		var ports []string
		for _, p := range c.Ports {
			if p.PublicPort != 0 {
				ports = append(ports, fmt.Sprintf("%d->%d/%s", p.PublicPort, p.PrivatePort, p.Type))
			} else {
				ports = append(ports, fmt.Sprintf("%d/%s", p.PrivatePort, p.Type))
			}
		}
		out = append(out, item{
			ID:     c.ID,
			Name:   name,
			Image:  c.Image,
			State:  c.State,
			Status: c.Status,
			Ports:  joinPorts(ports),
		})
	}
	return out, nil
}

func (e *dockerEngine) Restart(ctx context.Context, id string, timeoutSec int) error {
	t := timeoutSec
	return e.cli.ContainerRestart(ctx, id, container.StopOptions{Timeout: &t})
}

func (e *dockerEngine) Running(ctx context.Context, id string) (bool, error) {
	j, err := e.cli.ContainerInspect(ctx, id)
	if err != nil {
		return false, err
	}
	if j.ContainerJSONBase == nil || j.State == nil {
		return false, nil
	}
	return j.State.Running, nil
}
