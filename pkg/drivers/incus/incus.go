package incus

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	incus "github.com/lxc/incus/client"
	"github.com/lxc/incus/shared/api"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/drivers/cloudinit"
)

const (
	// sshProxyBasePort is the starting port for SSH proxy device allocation.
	// Each instance gets a unique port on its host node: basePort, basePort+1, ...
	sshProxyBasePort = 2201
	// sshProxyDeviceName is the Incus device name for the SSH proxy.
	sshProxyDeviceName = "onesystem-ssh"
)

type IncusProvider struct {
	client incus.InstanceServer
	host   string

	// nodeIPs caches cluster member name → public IP (extracted from URL).
	nodeIPs   map[string]string
	nodeIPsMu sync.RWMutex
}

// NewIncusProvider creates a new Incus provider.
// Connects to a remote Incus server via TLS or Unix socket (if host is empty/local).
// For Phase 2, we assume certificate auth is handled by the environment or forwarded.
func NewIncusProvider(host, certFile, keyFile string) (*IncusProvider, error) {
	var c incus.InstanceServer
	var err error

	if host == "" || host == "unix://" {
		// Connect to local socket
		c, err = incus.ConnectIncusUnix("", nil)
	} else {
		// Read Cert/Key files
		var readErr error
		certBytes, readErr := os.ReadFile(certFile)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read cert file: %w", readErr)
		}
		keyBytes, readErr := os.ReadFile(keyFile)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read key file: %w", readErr)
		}

		// Connect to remote HTTPS
		args := &incus.ConnectionArgs{
			TLSClientCert:      string(certBytes),
			TLSClientKey:       string(keyBytes),
			InsecureSkipVerify: true, // For self-signed dev setups
		}
		c, err = incus.ConnectIncus(host, args)
	}

	if err != nil {
		return nil, err
	}

	return &IncusProvider{
		client: c,
		host:   host,
	}, nil
}

func (p *IncusProvider) Name() string {
	return "incus"
}

func (p *IncusProvider) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	// Construct Cloud-Init User Data
	var userData string
	if req.UserData != "" {
		userData = req.UserData
	} else if req.SSHKey != "" {
		var err error
		userData, err = cloudinit.GenerateUserData(req.SSHKey, nil)
		if err != nil {
			return nil, err
		}
	}

	config := map[string]string{
		"security.nesting": "true",
	}
	if userData != "" {
		config["user.user-data"] = userData
	}

	// Resource limits from labels or Flavor.
	if cpu := req.Labels["cpu"]; cpu != "" {
		config["limits.cpu"] = cpu
	}
	if mem := req.Labels["memory"]; mem != "" {
		config["limits.memory"] = mem
	}

	// Devices: root disk size, GPU passthrough.
	devices := map[string]map[string]string{}
	if diskSize := req.Labels["disk"]; diskSize != "" {
		// e.g. "50GB" → root device with size limit
		devices["root"] = map[string]string{
			"type": "disk",
			"pool": "default",
			"path": "/",
			"size": diskSize,
		}
	}
	if req.Labels["gpu"] == "true" || req.Labels["gpu"] == "all" {
		// GPU passthrough: all GPUs on the host
		devices["gpu"] = map[string]string{
			"type": "gpu",
		}
	} else if gpuID := req.Labels["gpu"]; gpuID != "" && gpuID != "false" {
		// Specific GPU by PCI address or ID
		devices["gpu"] = map[string]string{
			"type":    "gpu",
			"pci":     gpuID,
		}
	}

	// Instance Type (Container vs VM).
	instType := api.InstanceTypeContainer
	if req.Labels["type"] == "vm" {
		instType = api.InstanceTypeVM
	}

	// Instance Source Logic.
	source := api.InstanceSource{
		Type: "image",
	}

	if strings.HasPrefix(req.Image, "images:") {
		source.Mode = "pull"
		source.Server = "https://images.lxd.canonical.com"
		source.Protocol = "simplestreams"
		source.Alias = strings.TrimPrefix(req.Image, "images:")
	} else if strings.HasPrefix(req.Image, "ubuntu:") {
		source.Mode = "pull"
		source.Server = "https://cloud-images.ubuntu.com/releases"
		source.Protocol = "simplestreams"
		source.Alias = strings.TrimPrefix(req.Image, "ubuntu:")
	} else {
		source.Alias = req.Image
	}

	createReq := api.InstancesPost{
		Name:   req.Name,
		Source: source,
		Type:   instType,
		InstancePut: api.InstancePut{
			Config:   config,
			Devices:  devices,
			Profiles: []string{"default"},
		},
	}

	// Target a specific cluster node if requested.
	client := p.client
	if target := req.Labels["target"]; target != "" {
		client = client.UseTarget(target)
	}

	op, err := client.CreateInstance(createReq)
	if err != nil {
		return nil, err
	}

	if err := op.Wait(); err != nil {
		return nil, err
	}

	// Start the instance.
	reqState := api.InstanceStatePut{
		Action:  "start",
		Timeout: -1,
	}
	op, err = p.client.UpdateInstanceState(req.Name, reqState, "")
	if err != nil {
		return nil, err
	}
	if err := op.Wait(); err != nil {
		return nil, err
	}

	// Add SSH proxy device for public IP access.
	if err := p.addSSHProxy(req.Name); err != nil {
		log.Printf("[incus] warning: failed to add SSH proxy for %s: %v", req.Name, err)
	}

	return p.GetInstance(ctx, req.Name)
}

func (p *IncusProvider) DeleteInstance(ctx context.Context, id string) error {
	// Force stop and delete
	req := api.InstanceStatePut{
		Action: "stop",
		Force:  true,
	}

	// Try to stop first
	op, err := p.client.UpdateInstanceState(id, req, "")
	if err == nil {
		op.Wait()
	}

	op, err = p.client.DeleteInstance(id)
	if err != nil {
		return err
	}
	return op.Wait()
}

func (p *IncusProvider) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	instances, err := p.client.GetInstances(api.InstanceTypeAny)
	if err != nil {
		return nil, err
	}

	var result []drivers.Instance
	for _, inst := range instances {
		mapped := p.mapToInstance(inst)

		// Enrich with hardware info from Incus config.
		mapped.CPU = parseIncusCPU(inst.ExpandedConfig)
		mapped.MemoryMB = parseIncusMemoryMB(inst.ExpandedConfig)

		// Fetch IP per instance (acceptable for small pools ~10-20 instances).
		state, _, stateErr := p.client.GetInstanceState(inst.Name)
		if stateErr == nil && state != nil && state.Network != nil {
			for _, net := range state.Network {
				for _, addr := range net.Addresses {
					if addr.Family == "inet" && addr.Scope == "global" {
						mapped.PrivateIP = addr.Address
						break
					}
				}
				if mapped.PrivateIP != "" {
					break
				}
			}
		}

		result = append(result, mapped)
	}
	return result, nil
}

func (p *IncusProvider) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	inst, _, err := p.client.GetInstance(id)
	if err != nil {
		return nil, err
	}
	return p.mapPtrToInstance(inst), nil
}

func (p *IncusProvider) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
	inst, _, err := p.client.GetInstance(id)
	if err != nil {
		return nil, err
	}

	// Check for SSH proxy device → use host node public IP + mapped port.
	if dev := findSSHProxyDevice(inst.ExpandedDevices); dev != nil {
		port := parseProxyPort(dev["listen"])
		if port > 0 {
			hostIP := p.getNodePublicIP(inst.Location)
			if hostIP != "" {
				return &drivers.SSHInfo{
					Hostname: hostIP,
					Port:     port,
					User:     "root",
				}, nil
			}
		}
	}

	// Fallback: use container private IP directly.
	mapped := p.mapPtrToInstance(inst)
	if mapped.PrivateIP == "" {
		return nil, fmt.Errorf("instance %s has no IP address", id)
	}
	return &drivers.SSHInfo{
		Hostname: mapped.PrivateIP,
		Port:     22,
		User:     "root",
	}, nil
}

func (p *IncusProvider) ListNodes(ctx context.Context) ([]drivers.HostNode, error) {
	members, err := p.client.GetClusterMembers()
	if err != nil {
		return nil, fmt.Errorf("GetClusterMembers: %w", err)
	}

	var nodes []drivers.HostNode
	for _, m := range members {
		node := drivers.HostNode{
			Name:    m.ServerName,
			Address: m.URL,
			Status:  m.Status,
			Roles:   m.Roles,
			Arch:    m.Architecture,
		}

		// Use GetServerResources via UseTarget for accurate hardware info
		// (CPU cores, physical disk, GPU cards).
		targetClient := p.client.UseTarget(m.ServerName)
		res, resErr := targetClient.GetServerResources()
		if resErr == nil && res != nil {
			node.CPU = int(res.CPU.Total)
			node.MemoryMB = int(res.Memory.Total / 1024 / 1024)

			// Sum physical disk sizes.
			var totalDisk uint64
			for _, disk := range res.Storage.Disks {
				totalDisk += disk.Size
			}
			node.DiskGB = int(totalDisk / 1024 / 1024 / 1024)

			// Collect GPU cards.
			for _, card := range res.GPU.Cards {
				gpu := drivers.GPUInfo{
					Driver: card.Driver,
				}
				if card.Nvidia != nil {
					gpu.Vendor = "NVIDIA"
					gpu.Model = card.Nvidia.Model
					if gpu.Model == "" {
						gpu.Model = card.Nvidia.Brand
					}
					gpu.CUDAVersion = card.Nvidia.CUDAVersion
					gpu.NVRMVersion = card.Nvidia.NVRMVersion
				} else {
					// Non-NVIDIA GPU: use PCI vendor/product if available
					gpu.Vendor = card.Vendor
					gpu.Model = card.Product
				}
				node.GPUs = append(node.GPUs, gpu)
			}
		} else {
			// Fallback to ClusterMemberState (less accurate, no GPU/CPU).
			state, _, stateErr := p.client.GetClusterMemberState(m.ServerName)
			if stateErr == nil && state != nil {
				node.MemoryMB = int(state.SysInfo.TotalRAM / 1024 / 1024)
			}
		}

		// Storage pool allocatable size (what Incus can actually assign to instances).
		state, _, stateErr := p.client.GetClusterMemberState(m.ServerName)
		if stateErr == nil && state != nil {
			var poolTotal uint64
			for _, pool := range state.StoragePools {
				poolTotal += pool.Space.Total
			}
			node.PoolGB = int(poolTotal / 1024 / 1024 / 1024)
		}

		nodes = append(nodes, node)
	}
	return nodes, nil
}

// --- SSH Proxy & Node IP helpers ---

// addSSHProxy adds a proxy device to an instance for SSH access via the host node's public IP.
// It allocates the next available port on the host node starting from sshProxyBasePort.
func (p *IncusProvider) addSSHProxy(instanceName string) error {
	// Get instance to find its location (cluster node).
	inst, etag, err := p.client.GetInstance(instanceName)
	if err != nil {
		return fmt.Errorf("get instance: %w", err)
	}

	// Find next available port on this node.
	port, err := p.allocateProxyPort(inst.Location)
	if err != nil {
		return fmt.Errorf("allocate port: %w", err)
	}

	// Add proxy device.
	if inst.Devices == nil {
		inst.Devices = map[string]map[string]string{}
	}
	inst.Devices[sshProxyDeviceName] = map[string]string{
		"type":    "proxy",
		"listen":  fmt.Sprintf("tcp:0.0.0.0:%d", port),
		"connect": "tcp:127.0.0.1:22",
	}

	op, err := p.client.UpdateInstance(instanceName, inst.Writable(), etag)
	if err != nil {
		return fmt.Errorf("update instance devices: %w", err)
	}
	return op.Wait()
}

// allocateProxyPort scans all instances on a given node and returns the next free port.
func (p *IncusProvider) allocateProxyPort(nodeName string) (int, error) {
	instances, err := p.client.GetInstances(api.InstanceTypeAny)
	if err != nil {
		return 0, err
	}

	usedPorts := map[int]bool{}
	for _, inst := range instances {
		if inst.Location != nodeName {
			continue
		}
		if dev := findSSHProxyDevice(inst.ExpandedDevices); dev != nil {
			if port := parseProxyPort(dev["listen"]); port > 0 {
				usedPorts[port] = true
			}
		}
	}

	// Find first available port.
	for port := sshProxyBasePort; port < sshProxyBasePort+1000; port++ {
		if !usedPorts[port] {
			return port, nil
		}
	}
	return 0, fmt.Errorf("no available proxy ports on node %s", nodeName)
}

// findSSHProxyDevice looks for an SSH proxy device in the instance's devices.
// It checks for the standard name and common alternatives.
func findSSHProxyDevice(devices map[string]map[string]string) map[string]string {
	// Check standard name first.
	if dev, ok := devices[sshProxyDeviceName]; ok && dev["type"] == "proxy" {
		return dev
	}
	// Check common alternatives (e.g., manually created).
	for name, dev := range devices {
		if dev["type"] == "proxy" && strings.Contains(dev["connect"], ":22") {
			if strings.Contains(name, "ssh") {
				return dev
			}
		}
	}
	return nil
}

// parseProxyPort extracts the port number from an Incus proxy listen string like "tcp:0.0.0.0:2201".
func parseProxyPort(listen string) int {
	// Format: "tcp:0.0.0.0:2201"
	parts := strings.Split(listen, ":")
	if len(parts) < 3 {
		return 0
	}
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0
	}
	return port
}

// getNodePublicIP returns the public IP of a cluster node by name.
// It caches the node IP map and refreshes from cluster members if needed.
func (p *IncusProvider) getNodePublicIP(nodeName string) string {
	p.nodeIPsMu.RLock()
	if ip, ok := p.nodeIPs[nodeName]; ok {
		p.nodeIPsMu.RUnlock()
		return ip
	}
	p.nodeIPsMu.RUnlock()

	// Refresh cache from cluster members.
	p.refreshNodeIPs()

	p.nodeIPsMu.RLock()
	defer p.nodeIPsMu.RUnlock()
	return p.nodeIPs[nodeName]
}

// refreshNodeIPs rebuilds the node name → public IP cache from cluster members.
func (p *IncusProvider) refreshNodeIPs() {
	members, err := p.client.GetClusterMembers()
	if err != nil {
		log.Printf("[incus] failed to refresh node IPs: %v", err)
		return
	}

	ips := make(map[string]string, len(members))
	for _, m := range members {
		// m.URL is like "https://180.152.69.206:8443"
		ip := extractIPFromURL(m.URL)
		if ip != "" {
			ips[m.ServerName] = ip
		}
	}

	p.nodeIPsMu.Lock()
	p.nodeIPs = ips
	p.nodeIPsMu.Unlock()
}

// extractIPFromURL extracts the host/IP from a URL like "https://180.152.69.206:8443".
func extractIPFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	return host
}

// --- Instance mapping helpers ---

func (p *IncusProvider) mapToInstance(inst api.Instance) drivers.Instance {
	status := drivers.InstanceStatusUnknown
	switch inst.Status {
	case "Running":
		status = drivers.InstanceStatusRunning
	case "Stopped":
		status = drivers.InstanceStatusStopped
	case "Error":
		status = drivers.InstanceStatusError
	}

	// Map Incus instance type.
	instType := "container"
	if inst.Type == "virtual-machine" {
		instType = "vm"
	}

	result := drivers.Instance{
		ID:        inst.Name,
		Name:      inst.Name,
		Provider:  p.Name(),
		Type:      instType,
		Node:      inst.Location,
		Status:    status,
		CreatedAt: inst.CreatedAt,
		Labels:    inst.Config,
	}

	// Extract SSH proxy port if present.
	if dev := findSSHProxyDevice(inst.ExpandedDevices); dev != nil {
		if port := parseProxyPort(dev["listen"]); port > 0 {
			result.SSHPort = port
			result.PublicIP = p.getNodePublicIP(inst.Location)
		}
	}

	return result
}

func (p *IncusProvider) mapPtrToInstance(inst *api.Instance) *drivers.Instance {
	val := p.mapToInstance(*inst)

	// Try to fetch state for IP
	state, _, err := p.client.GetInstanceState(inst.Name)
	if err == nil && state != nil && state.Network != nil {
		// Find eth0 or generic
		for _, net := range state.Network {
			for _, addr := range net.Addresses {
				if addr.Family == "inet" && addr.Scope == "global" {
					val.PrivateIP = addr.Address
					break
				}
			}
		}
	}

	return &val
}

// parseIncusCPU extracts CPU limit from Incus expanded config.
// Incus uses "limits.cpu" (e.g. "2" or "0-3").
func parseIncusCPU(config map[string]string) int {
	val, ok := config["limits.cpu"]
	if !ok || val == "" {
		return 0
	}
	// Simple numeric case: "2"
	if n, err := strconv.Atoi(val); err == nil {
		return n
	}
	// Range case: "0-3" means 4 CPUs
	if parts := strings.SplitN(val, "-", 2); len(parts) == 2 {
		lo, err1 := strconv.Atoi(parts[0])
		hi, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil {
			return hi - lo + 1
		}
	}
	return 0
}

// parseIncusMemoryMB extracts memory limit from Incus expanded config.
// Incus uses "limits.memory" (e.g. "4GiB", "2048MiB", "4GB").
func parseIncusMemoryMB(config map[string]string) int {
	val, ok := config["limits.memory"]
	if !ok || val == "" {
		return 0
	}
	val = strings.TrimSpace(val)

	multiplier := 1 // default: bytes
	switch {
	case strings.HasSuffix(val, "GiB"):
		multiplier = 1024
		val = strings.TrimSuffix(val, "GiB")
	case strings.HasSuffix(val, "GB"):
		multiplier = 1000
		val = strings.TrimSuffix(val, "GB")
	case strings.HasSuffix(val, "MiB"):
		multiplier = 1
		val = strings.TrimSuffix(val, "MiB")
	case strings.HasSuffix(val, "MB"):
		multiplier = 1
		val = strings.TrimSuffix(val, "MB")
	}

	n, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil {
		return 0
	}
	return n * multiplier
}
