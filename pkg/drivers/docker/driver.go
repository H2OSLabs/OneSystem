package docker

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/models"
	"golang.org/x/crypto/ssh"
)

// SecretManager defines the interface for decrypting secrets
type SecretManager interface {
	DecryptMap(data map[string]interface{}) (map[string]string, error)
}

// Driver implements the drivers.Driver interface for Docker.
type Driver struct {
	client        *client.Client
	repo          *db.ResourceRepository
	secretManager SecretManager
}

// NewDriver creates a new Docker driver.
func NewDriver(repo *db.ResourceRepository, secretManager SecretManager) (*Driver, error) {
	// Initialize Docker client from environment variables (DOCKER_HOST, etc.)
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create docker client: %w", err)
	}

	return &Driver{
		client:        cli,
		repo:          repo,
		secretManager: secretManager,
	}, nil
}

// Name returns the driver name.
func (d *Driver) Name() string {
	return "docker"
}

// getClient returns a Docker client (and cleanup function) for the target node.
func (d *Driver) getClient(ctx context.Context, resource *models.Resource) (*client.Client, func(), error) {
	// 1. Check for node label
	if resource.Metadata == nil || resource.Metadata["labels"] == nil {
		return d.client, func() {}, nil
	}
	labels, _ := resource.Metadata["labels"].(map[string]interface{})
	nodeName, ok := labels["node"].(string)
	if !ok || nodeName == "" {
		// Local
		return d.client, func() {}, nil
	}

	// 2. Get Node/BMS resource
	node, err := d.repo.GetByKindAndName("BMS", nodeName)
	if err != nil {
		// Fallback to "Node" if BMS not found?
		// For now assume BMS as per the yaml
		return nil, nil, fmt.Errorf("failed to get node %s: %w", nodeName, err)
	}

	// 3. Extract connection details
	spec := node.Spec
	hostname, _ := spec["hostname"].(string)
	user, _ := spec["user"].(string)
	auth, _ := spec["auth"].(map[string]interface{})
	secretRef, _ := auth["secretRef"].(string)

	var port int = 22
	if p, ok := spec["sshPort"].(float64); ok {
		port = int(p)
	} else if p, ok := spec["sshPort"].(int); ok {
		port = p
	}

	if hostname == "" || user == "" || secretRef == "" {
		return nil, nil, fmt.Errorf("node %s missing hostname, user, or auth.secretRef", nodeName)
	}

	// 4. Get and Decrypt Secret
	secret, err := d.repo.GetByKindAndName("Secret", secretRef)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get auth secret %s: %w", secretRef, err)
	}

	data := make(map[string]interface{})
	if secret.Data != nil {
		data = map[string]interface{}(secret.Data)
	} else if secret.Metadata["stringData"] != nil { // Fallback if needed, though strictly internal logic handles this
		// Actually stringData is usually transient in Create. Data is persistent.
	}

	decrypted, err := d.secretManager.DecryptMap(data)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decrypt secret %s: %w", secretRef, err)
	}

	password := decrypted["password"]
	// TODO: Support privateKey if needed

	// 5. Dial SSH
	sshConfig := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", hostname, port)
	sshClient, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to dial ssh %s: %w", addr, err)
	}

	// 6. Create Docker Client over SSH
	httpClient := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return sshClient.Dial(network, addr)
			},
		},
		Timeout: 30 * time.Second, // Prevent indefinite hangs
	}

	cli, err := client.NewClientWithOpts(
		client.WithHTTPClient(httpClient),
		client.WithHost("http://localhost"),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		sshClient.Close()
		return nil, nil, fmt.Errorf("failed to create docker client over ssh: %w", err)
	}

	cleanup := func() {
		cli.Close()
		sshClient.Close()
	}

	return cli, cleanup, nil
}

// Reconcile ensures the Docker container exists and matches the spec.
func (d *Driver) Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
	// Only handle resources of kind "Container"
	if resource.Kind != "Container" {
		return nil, false, nil // Ignore other kinds
	}

	containerName := resource.Metadata["name"].(string)
	sidecarName := containerName + "-sidecar"
	log.Printf("[DockerDriver] Reconciling %s/%s", resource.Kind, containerName)

	// Get Client (Local or Remote)
	cli, cleanup, err := d.getClient(ctx, resource)
	if err != nil {
		return nil, false, err
	}
	defer cleanup()

	// Parse spec from resource
	spec := resource.Spec
	imageName, _ := spec["image"].(string)
	if imageName == "" {
		return nil, false, fmt.Errorf("spec.image is required")
	}

	// 1. Ensure Main Container
	// Use imageName variable
	log.Printf("[DockerDriver] Ensuring main container %s (image: %s)...", containerName, imageName)
	mainID, err := d.ensureContainer(ctx, cli, containerName, imageName, spec, nil)
	if err != nil {
		log.Printf("[DockerDriver] ERROR: Failed to ensure main container: %v", err)
		return nil, false, fmt.Errorf("failed to ensure main container: %w", err)
	}
	log.Printf("[DockerDriver] Main container ensured. ID: %s", mainID)

	// 2. Ensure Sidecar (SSH)
	sidecarCmd := "apk add --no-cache openssh && " +
		"echo 'PermitRootLogin yes' >> /etc/ssh/sshd_config && " +
		"echo 'PermitEmptyPasswords yes' >> /etc/ssh/sshd_config && " +
		"ssh-keygen -A && " +
		"passwd -d root && " +
		"/usr/sbin/sshd -D"

	sidecarConfig := &container.Config{
		Image: "registry.h2os.cloud/alpine:latest-arm64",
		Cmd:   []string{"/bin/sh", "-c", sidecarCmd},
		ExposedPorts: nat.PortSet{
			"22/tcp": struct{}{},
		},
	}
	sidecarHostConfig := &container.HostConfig{
		AutoRemove: true,
		PidMode:    container.PidMode("container:" + mainID),
		PortBindings: nat.PortMap{
			"22/tcp": []nat.PortBinding{
				{HostIP: "0.0.0.0", HostPort: "0"}, // Random port
			},
		},
	}

	log.Printf("[DockerDriver] Ensuring sidecar container %s...", sidecarName)
	_, err = d.ensureContainer(ctx, cli, sidecarName, "registry.h2os.cloud/alpine:latest-arm64", nil, func() (*container.Config, *container.HostConfig) {
		return sidecarConfig, sidecarHostConfig
	})
	if err != nil {
		log.Printf("[DockerDriver] ERROR: Failed to ensure sidecar: %v", err)
		return nil, false, fmt.Errorf("failed to ensure sidecar: %w", err)
	}
	log.Printf("[DockerDriver] Sidecar container ensured.")

	// 3. Update Status with SSH Port
	sidecarInfo, err := cli.ContainerInspect(ctx, sidecarName)
	if err != nil {
		log.Printf("[DockerDriver] ERROR: Failed to inspect sidecar: %v", err)
		return nil, false, fmt.Errorf("failed to inspect sidecar: %w", err)
	}
	log.Printf("[DockerDriver] Sidecar inspected. Ports: %v", sidecarInfo.NetworkSettings.Ports)

	modified := false
	if resource.Status == nil {
		resource.Status = make(models.JSONB)
	}

	// Extract mapped port
	if bindings, ok := sidecarInfo.NetworkSettings.Ports["22/tcp"]; ok && len(bindings) > 0 {
		hostPort := bindings[0].HostPort
		log.Printf("[DockerDriver] Found SSH Port: %s", hostPort)
		if resource.Status["sshPort"] != hostPort {
			resource.Status["sshPort"] = hostPort
			modified = true
		}
	} else {
		log.Printf("[DockerDriver] WARNING: No SSH port mapping found for sidecar.")
	}

	return resource, modified, nil
}

// ensureContainer helper
func (d *Driver) ensureContainer(ctx context.Context, cli *client.Client, name, imageName string, spec map[string]interface{}, customConfig func() (*container.Config, *container.HostConfig)) (string, error) {
	info, err := cli.ContainerInspect(ctx, name)
	if err == nil {
		// Encure running
		if !info.State.Running {
			if err := cli.ContainerStart(ctx, info.ID, container.StartOptions{}); err != nil {
				return "", err
			}
		}
		return info.ID, nil
	}

	if !client.IsErrNotFound(err) {
		return "", err
	}

	// Create
	log.Printf("[DockerDriver] Creating container %s", name)

	// Pull image (best effort)
	reader, err := cli.ImagePull(ctx, imageName, image.PullOptions{})
	if err == nil {
		// Wait for pull to complete
		io.Copy(io.Discard, reader)
		reader.Close()
	}

	var config *container.Config
	var hostConfig *container.HostConfig

	if customConfig != nil {
		config, hostConfig = customConfig()
	} else {
		// Default Main Container Config
		config = &container.Config{
			Image: imageName,
		}

		// Handle Command
		if spec != nil {
			if cmd, ok := spec["command"].([]interface{}); ok {
				var cmdResult []string
				for _, c := range cmd {
					if s, ok := c.(string); ok {
						cmdResult = append(cmdResult, s)
					}
				}
				config.Cmd = cmdResult
			} else if cmd, ok := spec["command"].([]string); ok {
				// Handle pure string array if coming from typed struct (less likely with generic map)
				config.Cmd = cmd
			}
		}

		hostConfig = &container.HostConfig{
			AutoRemove: true,
		}
		// Port mapping for main container
		if spec != nil {
			if ports, ok := spec["ports"].([]interface{}); ok {
				portMap := make(nat.PortMap)
				for _, p := range ports {
					// Dummy logic to satisfy compiler usage
					_ = p
				}
				hostConfig.PortBindings = portMap
			}
		}
	}

	log.Printf("[DockerDriver] Container %s Config Cmd: %v", name, config.Cmd)

	resp, err := cli.ContainerCreate(ctx, config, hostConfig, nil, nil, name)
	if err != nil {
		return "", err
	}

	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return "", err
	}

	return resp.ID, nil
}

// Delete removes the Docker container.
func (d *Driver) Delete(ctx context.Context, resource *models.Resource) error {
	if resource.Kind != "Container" {
		return nil
	}

	containerName := resource.Metadata["name"].(string)
	sidecarName := containerName + "-sidecar"

	log.Printf("[DockerDriver] Deleting %s/%s", resource.Kind, containerName)

	// Get Client (Local or Remote)
	cli, cleanup, err := d.getClient(ctx, resource)
	if err != nil {
		return err
	}
	defer cleanup()

	// Force remove sidecar first
	_ = cli.ContainerRemove(ctx, sidecarName, container.RemoveOptions{Force: true})

	// Force remove container
	err = cli.ContainerRemove(ctx, containerName, container.RemoveOptions{
		Force: true,
	})
	if err != nil && !client.IsErrNotFound(err) {
		return fmt.Errorf("failed to remove container: %w", err)
	}

	return nil
}

// Check if Driver implements the interface
var _ drivers.Driver = &Driver{}
