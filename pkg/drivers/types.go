package drivers

import "time"

// InstanceStatus represents the state of a cloud instance.
type InstanceStatus string

const (
	InstanceStatusRunning InstanceStatus = "Running"
	InstanceStatusStopped InstanceStatus = "Stopped"
	InstanceStatusPending InstanceStatus = "Pending"
	InstanceStatusError   InstanceStatus = "Error"
	InstanceStatusUnknown InstanceStatus = "Unknown"
)

// Instance represents a computed resource (VM, Container, or Bare Metal).
// For non-compute providers (e.g., OneAPI), Spec carries provider-specific data.
type Instance struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Provider  string                 `json:"provider"`           // e.g., "aliyun", "incus", "oneapi"
	Type      string                 `json:"type,omitempty"`     // "container", "vm", or provider-specific
	Node      string                 `json:"node,omitempty"`     // cluster node name (e.g., "tegra-ubuntu-01")
	Region    string                 `json:"region"`
	Zone      string                 `json:"zone,omitempty"`
	Status    InstanceStatus         `json:"status"`
	PublicIP  string                 `json:"public_ip,omitempty"`
	PrivateIP string                 `json:"private_ip,omitempty"`
	SSHPort   int                    `json:"ssh_port,omitempty"` // proxy port on host node (0 = use 22)
	CPU       int                    `json:"cpu"`
	MemoryMB  int                    `json:"memory_mb"`
	Labels    map[string]string      `json:"labels,omitempty"`
	Spec      map[string]interface{} `json:"spec,omitempty"` // provider-specific resource spec (merged into resource on discovery)
	CreatedAt time.Time              `json:"created_at"`
}

// CreateRequest contains parameters for creating a new instance.
type CreateRequest struct {
	Name     string            `json:"name"`
	Image    string            `json:"image"`  // e.g., "ubuntu_22_04"
	Flavor   string            `json:"flavor"` // e.g., "ecs.g6.large" or "2c4g"
	Region   string            `json:"region"`
	Zone     string            `json:"zone,omitempty"`
	Labels   map[string]string `json:"labels,omitempty"`
	UserData string            `json:"user_data,omitempty"` // Cloud-Init script
	SSHKey   string            `json:"ssh_key,omitempty"`   // Public Key
}

// HostNode represents a physical or virtual host machine in a cluster.
type HostNode struct {
	Name     string            `json:"name"`
	Address  string            `json:"address"`  // IP:port or URL
	Status   string            `json:"status"`   // "Online", "Offline", "Evacuated"
	Roles    []string          `json:"roles"`    // e.g., "database", "database-leader"
	CPU      int               `json:"cpu"`      // total CPU cores (threads)
	MemoryMB int               `json:"memory_mb"`
	DiskGB   int               `json:"disk_gb"`  // total physical disk
	PoolGB   int               `json:"pool_gb"`  // allocatable storage pool size
	Arch     string            `json:"arch"`     // e.g., "aarch64", "x86_64"
	GPUs     []GPUInfo         `json:"gpus,omitempty"`
	Labels   map[string]string `json:"labels,omitempty"`
}

// GPUInfo represents a GPU card on a host node.
type GPUInfo struct {
	Vendor      string `json:"vendor"`                 // e.g., "NVIDIA"
	Model       string `json:"model"`                  // e.g., "Orin (nvgpu)"
	Driver      string `json:"driver,omitempty"`        // kernel driver
	CUDAVersion string `json:"cuda_version,omitempty"`
	NVRMVersion string `json:"nvrm_version,omitempty"` // NVIDIA driver version
}

// SSHInfo contains connection details for an instance.
type SSHInfo struct {
	Hostname string `json:"hostname"` // IP or FQDN
	Port     int    `json:"port"`
	User     string `json:"user"`
	KeyPath  string `json:"key_path,omitempty"` // Path to private key (for legacy access)
}
