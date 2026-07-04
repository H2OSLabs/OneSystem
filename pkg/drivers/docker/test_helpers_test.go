package docker_test

import (
	"context"
	"testing"

	"github.com/docker/docker/client"
)

func requireDockerDaemon(t *testing.T) {
	t.Helper()

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skipf("Docker client unavailable: %v", err)
	}
	defer cli.Close()

	if _, err := cli.Ping(context.Background()); err != nil {
		t.Skipf("Docker daemon unavailable: %v", err)
	}
}
