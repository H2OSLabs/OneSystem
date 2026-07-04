package drivers

import "context"

// Provider defines the standard interface for Cloud/Infrastructure Providers in Phase 2.
// It abstracts differences between Public Cloud (Aliyun, etc.) and Private Cloud (Incus).
type Provider interface {
	// Name returns the provider identifier (e.g., "aliyun", "incus").
	Name() string

	// CreateInstance provisions a new instance.
	CreateInstance(ctx context.Context, req CreateRequest) (*Instance, error)

	// DeleteInstance removes an instance.
	DeleteInstance(ctx context.Context, id string) error

	// ListInstances returns all instances managed by this provider.
	ListInstances(ctx context.Context) ([]Instance, error)

	// GetInstance retrieves a specific instance by ID.
	GetInstance(ctx context.Context, id string) (*Instance, error)

	// GetSSHInfo returns connection details for an instance.
	GetSSHInfo(ctx context.Context, id string) (*SSHInfo, error)
}

// ClusterProvider is an optional interface for providers that manage a cluster of host nodes.
// DiscoveryController checks for this interface to also discover physical/virtual host machines.
type ClusterProvider interface {
	Provider

	// ListNodes returns all host nodes (physical or virtual machines) in the cluster.
	ListNodes(ctx context.Context) ([]HostNode, error)
}
