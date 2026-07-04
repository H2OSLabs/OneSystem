package docker_test

import (
	"context"
	"os"
	"testing"

	"github.com/docker/docker/client"
)

func TestDebugConnection(t *testing.T) {
	requireDockerDaemon(t)

	host := os.Getenv("DOCKER_HOST")
	t.Logf("DOCKER_HOST: %s", host)

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	ctx := context.Background()
	ping, err := cli.Ping(ctx)
	if err != nil {
		t.Fatalf("Ping failed: %v", err)
	}
	t.Logf("Ping success: API Version %s", ping.APIVersion)
}
