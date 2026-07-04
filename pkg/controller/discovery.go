package controller

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
)

// DiscoveryController periodically scans registered Providers to discover
// infrastructure instances and register them as OneSystem resources.
//
// It follows the same Desired State → Reconcile pattern as other controllers:
// - Pool Config (Config kind with label respool.type=pool-config) is the Desired State
// - DiscoveryController reconciles by calling Provider.ListInstances()
// - New instances are created as Resources; disappeared instances are marked Terminated
type DiscoveryController struct {
	repo      *db.ResourceRepository
	bus       eventbus.Bus
	providers map[string]drivers.Provider // name → provider
	interval  time.Duration              // default scan interval
}

// DiscoveryResult holds the outcome of a single discovery run for one pool.
type DiscoveryResult struct {
	Pool     string `json:"pool"`
	Found    int    `json:"found"`    // newly created
	Lost     int    `json:"lost"`     // marked terminated
	Synced   int    `json:"synced"`   // status updated
	Total    int    `json:"total"`    // total in pool after scan
	Duration string `json:"duration"` // scan duration
}

// NewDiscoveryController creates a new discovery controller.
func NewDiscoveryController(repo *db.ResourceRepository, bus eventbus.Bus, interval time.Duration) *DiscoveryController {
	return &DiscoveryController{
		repo:      repo,
		bus:       bus,
		providers: make(map[string]drivers.Provider),
		interval:  interval,
	}
}

// RegisterProvider registers a provider for discovery.
func (dc *DiscoveryController) RegisterProvider(provider drivers.Provider) {
	dc.providers[provider.Name()] = provider
	log.Printf("[discovery] registered provider: %s", provider.Name())
}

// Start begins the discovery loop. It blocks until ctx is cancelled.
func (dc *DiscoveryController) Start(ctx context.Context) {
	log.Printf("[discovery] controller started (interval=%s, providers=%d)", dc.interval, len(dc.providers))

	// Run once immediately on startup.
	dc.RunAll(ctx)

	ticker := time.NewTicker(dc.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("[discovery] controller stopped")
			return
		case <-ticker.C:
			dc.RunAll(ctx)
		}
	}
}

// RunAll scans all pool configs and runs discovery for each.
func (dc *DiscoveryController) RunAll(ctx context.Context) {
	pools, err := dc.findPoolConfigs()
	if err != nil {
		log.Printf("[discovery] failed to find pool configs: %v", err)
		return
	}

	if len(pools) == 0 {
		return
	}

	for _, pool := range pools {
		result, err := dc.DiscoverPool(ctx, &pool)
		if err != nil {
			ns := pool.GetNamespace()
			name := pool.GetName()
			log.Printf("[discovery] pool %s/%s error: %v", ns, name, err)
			continue
		}
		if result.Found > 0 || result.Lost > 0 {
			log.Printf("[discovery] pool %s: found=%d, lost=%d, synced=%d, total=%d (%s)",
				result.Pool, result.Found, result.Lost, result.Synced, result.Total, result.Duration)
		}
	}
}

// DiscoverPool runs a single discovery cycle for one pool config.
// This is also used for manual "one pool discover" triggers.
func (dc *DiscoveryController) DiscoverPool(ctx context.Context, poolConfig *models.Resource) (*DiscoveryResult, error) {
	start := time.Now()
	poolNS := poolConfig.GetNamespace()
	poolName := poolConfig.GetName()

	// Parse discovery config from spec.
	discovery, err := parseDiscoveryConfig(poolConfig.Spec)
	if err != nil {
		return nil, fmt.Errorf("invalid pool config %s/%s: %w", poolNS, poolName, err)
	}

	if !discovery.Enabled {
		return &DiscoveryResult{Pool: poolNS}, nil
	}

	// Get provider.
	provider, ok := dc.providers[discovery.Provider]
	if !ok {
		return nil, fmt.Errorf("provider %q not registered", discovery.Provider)
	}

	// 1. List instances from provider.
	instances, err := provider.ListInstances(ctx)
	if err != nil {
		return nil, fmt.Errorf("ListInstances failed for provider %s: %w", discovery.Provider, err)
	}

	// 2. Filter by match rules.
	matched := filterInstances(instances, discovery.Match)

	// 3. Get existing resources in this pool namespace.
	targetKind := discovery.Defaults.Kind
	if targetKind == "" {
		targetKind = "IncusInstance"
	}
	existing, err := dc.listPoolResources(targetKind, poolNS)
	if err != nil {
		return nil, fmt.Errorf("failed to list existing resources: %w", err)
	}

	// Build lookup map: name → Resource
	existingMap := make(map[string]*models.Resource, len(existing))
	for i := range existing {
		existingMap[existing[i].GetName()] = &existing[i]
	}

	result := &DiscoveryResult{Pool: poolNS}

	// 4. Process matched instances.
	now := time.Now().UTC()
	for _, inst := range matched {
		if res, found := existingMap[inst.Name]; found {
			// 4a. Existing → sync status.
			modified := syncResourceStatus(res, inst, now)
			if modified {
				if err := dc.repo.Update(res); err != nil {
					log.Printf("[discovery] failed to sync %s/%s: %v", poolNS, inst.Name, err)
				}
			}
			result.Synced++
			delete(existingMap, inst.Name)
		} else {
			// 4b. New → create resource.
			resource := dc.buildResource(inst, poolConfig, discovery, provider, now)
			if err := dc.repo.Create(resource); err != nil {
				log.Printf("[discovery] failed to create %s/%s: %v", poolNS, inst.Name, err)
				continue
			}
			result.Found++

			// Publish events.
			if dc.bus != nil {
				_ = dc.bus.Publish(ctx, "resource.created", resource)
				_ = dc.bus.Publish(ctx, "discovery.found", resource)
			}
		}
	}

	// 4c. Remaining in existingMap → provider side gone, mark Terminated.
	for _, orphan := range existingMap {
		// Only mark if managed by discovery and not already terminated.
		labels := orphan.GetLabels()
		if labels["managed-by"] != "discovery" {
			continue
		}
		phase, _ := orphan.Status["phase"].(string)
		if phase == "Terminated" {
			continue
		}

		if orphan.Status == nil {
			orphan.Status = models.JSONB{}
		}
		orphan.Status["phase"] = "Terminated"
		orphan.Status["terminated_at"] = now.Format(time.RFC3339)
		orphan.Status["terminated_reason"] = "not_found_in_provider"
		orphan.Status["last_synced_at"] = now.Format(time.RFC3339)

		if err := dc.repo.Update(orphan); err != nil {
			log.Printf("[discovery] failed to mark terminated %s/%s: %v", poolNS, orphan.GetName(), err)
			continue
		}
		result.Lost++

		if dc.bus != nil {
			_ = dc.bus.Publish(ctx, "discovery.lost", orphan)
		}
	}

	// 5. Update pool config status with summary.
	result.Total = result.Found + result.Synced
	result.Duration = time.Since(start).Round(time.Millisecond).String()

	dc.updatePoolSummary(poolConfig, result, now)

	// 6. Discover cluster host nodes if provider supports it and config enables it.
	if discovery.DiscoverNodes {
		if cp, ok := provider.(drivers.ClusterProvider); ok {
			nodeResult, nodeErr := dc.discoverNodes(ctx, cp, poolConfig, discovery, now)
			if nodeErr != nil {
				log.Printf("[discovery] node discovery failed for pool %s: %v", poolNS, nodeErr)
			} else {
				result.Found += nodeResult.Found
				result.Lost += nodeResult.Lost
				result.Synced += nodeResult.Synced
				result.Total += nodeResult.Total
			}
		}
	}

	// 7. Publish sync complete event.
	if dc.bus != nil {
		_ = dc.bus.Publish(ctx, "discovery.synced", result)
	}

	return result, nil
}

// discoverNodes discovers cluster host nodes and registers them as resources.
func (dc *DiscoveryController) discoverNodes(
	ctx context.Context,
	cp drivers.ClusterProvider,
	poolConfig *models.Resource,
	discovery *discoveryConfig,
	now time.Time,
) (*DiscoveryResult, error) {
	poolNS := poolConfig.GetNamespace()

	nodes, err := cp.ListNodes(ctx)
	if err != nil {
		return nil, err
	}

	nodeKind := "HostNode"

	existing, err := dc.listPoolResources(nodeKind, poolNS)
	if err != nil {
		return nil, fmt.Errorf("failed to list existing host nodes: %w", err)
	}

	existingMap := make(map[string]*models.Resource, len(existing))
	for i := range existing {
		existingMap[existing[i].GetName()] = &existing[i]
	}

	result := &DiscoveryResult{Pool: poolNS}

	for _, node := range nodes {
		if res, found := existingMap[node.Name]; found {
			// Sync existing node status.
			modified := syncNodeStatus(res, node, now)
			if modified {
				if err := dc.repo.Update(res); err != nil {
					log.Printf("[discovery] failed to sync node %s/%s: %v", poolNS, node.Name, err)
				}
			}
			result.Synced++
			delete(existingMap, node.Name)
		} else {
			// Create new node resource.
			resource := dc.buildNodeResource(node, poolConfig, discovery, now)
			if err := dc.repo.Create(resource); err != nil {
				log.Printf("[discovery] failed to create node %s/%s: %v", poolNS, node.Name, err)
				continue
			}
			result.Found++

			if dc.bus != nil {
				_ = dc.bus.Publish(ctx, "resource.created", resource)
				_ = dc.bus.Publish(ctx, "discovery.node.found", resource)
			}
		}
	}

	// Mark disappeared nodes as Terminated.
	for _, orphan := range existingMap {
		labels := orphan.GetLabels()
		if labels["managed-by"] != "discovery" {
			continue
		}
		phase, _ := orphan.Status["phase"].(string)
		if phase == "Terminated" {
			continue
		}

		if orphan.Status == nil {
			orphan.Status = models.JSONB{}
		}
		orphan.Status["phase"] = "Offline"
		orphan.Status["offline_at"] = now.Format(time.RFC3339)
		orphan.Status["last_synced_at"] = now.Format(time.RFC3339)

		if err := dc.repo.Update(orphan); err != nil {
			log.Printf("[discovery] failed to mark node offline %s/%s: %v", poolNS, orphan.GetName(), err)
			continue
		}
		result.Lost++

		if dc.bus != nil {
			_ = dc.bus.Publish(ctx, "discovery.node.lost", orphan)
		}
	}

	result.Total = result.Found + result.Synced
	return result, nil
}

// buildNodeResource creates a Resource from a discovered host node.
func (dc *DiscoveryController) buildNodeResource(
	node drivers.HostNode,
	poolConfig *models.Resource,
	discovery *discoveryConfig,
	now time.Time,
) *models.Resource {
	poolNS := poolConfig.GetNamespace()

	labels := map[string]interface{}{
		"managed-by": "discovery",
		"provider":   discovery.Provider,
		"node-type":  "host",
	}
	for k, v := range node.Labels {
		labels[k] = v
	}
	for k, v := range discovery.Defaults.Labels {
		labels[k] = v
	}

	spec := models.JSONB{
		"provider": discovery.Provider,
		"address":  node.Address,
		"arch":     node.Arch,
		"roles":    node.Roles,
	}
	hardware := map[string]interface{}{}
	if node.CPU > 0 {
		hardware["cpu"] = node.CPU
	}
	if node.MemoryMB > 0 {
		hardware["memory_mb"] = node.MemoryMB
	}
	if node.DiskGB > 0 {
		hardware["disk_gb"] = node.DiskGB
	}
	if node.PoolGB > 0 {
		hardware["pool_gb"] = node.PoolGB
	}
	if len(node.GPUs) > 0 {
		gpus := make([]map[string]interface{}, 0, len(node.GPUs))
		for _, g := range node.GPUs {
			gpu := map[string]interface{}{
				"vendor": g.Vendor,
				"model":  g.Model,
			}
			if g.Driver != "" {
				gpu["driver"] = g.Driver
			}
			if g.CUDAVersion != "" {
				gpu["cuda_version"] = g.CUDAVersion
			}
			if g.NVRMVersion != "" {
				gpu["nvrm_version"] = g.NVRMVersion
			}
			gpus = append(gpus, gpu)
		}
		hardware["gpus"] = gpus
	}
	if len(hardware) > 0 {
		spec["hardware"] = hardware
	}

	status := models.JSONB{
		"phase":          node.Status,
		"discovered_at":  now.Format(time.RFC3339),
		"last_synced_at": now.Format(time.RFC3339),
	}

	return &models.Resource{
		APIVersion: "v1",
		Kind:       "HostNode",
		Metadata: models.JSONB{
			"name":      node.Name,
			"namespace": poolNS,
			"owner":     "system",
			"labels":    labels,
		},
		Spec:   spec,
		Status: status,
	}
}

// syncNodeStatus updates a host node resource's status from provider data.
func syncNodeStatus(res *models.Resource, node drivers.HostNode, now time.Time) bool {
	if res.Status == nil {
		res.Status = models.JSONB{}
	}

	modified := false

	if currentPhase, _ := res.Status["phase"].(string); currentPhase != node.Status {
		res.Status["phase"] = node.Status
		modified = true
	}

	// Update hardware if changed.
	if node.MemoryMB > 0 {
		if specMap, ok := res.Spec["hardware"].(map[string]interface{}); ok {
			if oldMem, _ := specMap["memory_mb"].(float64); int(oldMem) != node.MemoryMB {
				specMap["memory_mb"] = node.MemoryMB
				res.Spec["hardware"] = specMap
				modified = true
			}
		}
	}

	res.Status["last_synced_at"] = now.Format(time.RFC3339)
	return modified
}

// findPoolConfigs queries for all Config resources with label respool.type=pool-config.
func (dc *DiscoveryController) findPoolConfigs() ([]models.Resource, error) {
	var resources []models.Resource
	err := dc.repo.GormDB().
		Where("LOWER(kind) = ?", "config").
		Where("metadata->'labels'->>'respool.type' = ?", "pool-config").
		Find(&resources).Error
	return resources, err
}

// listPoolResources lists all resources of a given kind in a namespace.
func (dc *DiscoveryController) listPoolResources(kind, namespace string) ([]models.Resource, error) {
	var resources []models.Resource
	err := dc.repo.GormDB().
		Where("LOWER(kind) = ? AND COALESCE(metadata->>'namespace', 'default') = ?",
			strings.ToLower(kind), namespace).
		Find(&resources).Error
	return resources, err
}

// buildResource creates a new Resource from a discovered instance.
func (dc *DiscoveryController) buildResource(
	inst drivers.Instance,
	poolConfig *models.Resource,
	discovery *discoveryConfig,
	provider drivers.Provider,
	now time.Time,
) *models.Resource {
	poolNS := poolConfig.GetNamespace()

	// Build labels.
	labels := map[string]interface{}{
		"managed-by": "discovery",
		"provider":   provider.Name(),
	}
	// Merge instance labels (provider-specific).
	for k, v := range inst.Labels {
		labels[k] = v
	}
	// Merge default labels (higher priority).
	for k, v := range discovery.Defaults.Labels {
		labels[k] = v
	}

	// Build spec.
	spec := models.JSONB{
		"provider": provider.Name(),
	}

	// Merge provider-specific spec from instance (e.g., OneAPI channel details).
	for k, v := range inst.Spec {
		spec[k] = v
	}

	// Add compute-specific fields only when applicable.
	if inst.PrivateIP != "" || inst.PublicIP != "" || inst.SSHPort > 0 {
		spec["instance_type"] = inferInstanceType(inst)
		host := map[string]interface{}{
			"ssh_port": 22,
			"ssh_user": "root",
		}
		if inst.PrivateIP != "" {
			host["ip"] = inst.PrivateIP
		} else if inst.PublicIP != "" {
			host["ip"] = inst.PublicIP
		}
		spec["host"] = host
	}

	// Hardware info.
	hardware := map[string]interface{}{}
	if inst.CPU > 0 {
		hardware["cpu"] = inst.CPU
	}
	if inst.MemoryMB > 0 {
		hardware["memory_mb"] = inst.MemoryMB
	}
	if len(hardware) > 0 {
		spec["hardware"] = hardware
	}

	// Merge default spec fields (pricing, capacity, availability — highest priority).
	for k, v := range discovery.Defaults.Spec {
		spec[k] = v
	}

	// Build status.
	status := models.JSONB{
		"phase":          string(inst.Status),
		"discovered_at":  now.Format(time.RFC3339),
		"last_synced_at": now.Format(time.RFC3339),
		"provider_status":   string(inst.Status),
	}

	kind := discovery.Defaults.Kind
	if kind == "" {
		kind = "IncusInstance"
	}

	return &models.Resource{
		APIVersion: "v1",
		Kind:       kind,
		Metadata: models.JSONB{
			"name":      inst.Name,
			"namespace": poolNS,
			"owner":     "system",
			"labels":    labels,
		},
		Spec:   spec,
		Status: status,
	}
}

// updatePoolSummary updates the pool config's status with discovery summary.
func (dc *DiscoveryController) updatePoolSummary(poolConfig *models.Resource, result *DiscoveryResult, now time.Time) {
	if poolConfig.Status == nil {
		poolConfig.Status = models.JSONB{}
	}

	poolConfig.Status["last_discovery_at"] = now.Format(time.RFC3339)
	poolConfig.Status["total_resources"] = result.Total
	poolConfig.Status["last_found"] = result.Found
	poolConfig.Status["last_lost"] = result.Lost
	poolConfig.Status["last_synced"] = result.Synced
	poolConfig.Status["last_duration"] = result.Duration

	if err := dc.repo.Update(poolConfig); err != nil {
		log.Printf("[discovery] failed to update pool summary: %v", err)
	}
}

// syncResourceStatus updates a resource's status from provider instance data.
// Returns true if any field was modified.
func syncResourceStatus(res *models.Resource, inst drivers.Instance, now time.Time) bool {
	if res.Status == nil {
		res.Status = models.JSONB{}
	}

	modified := false

	// Sync phase.
	newPhase := string(inst.Status)
	if currentPhase, _ := res.Status["phase"].(string); currentPhase != newPhase {
		res.Status["phase"] = newPhase
		res.Status["provider_status"] = newPhase
		modified = true
	}

	// Sync IP (if available).
	ip := inst.PrivateIP
	if ip == "" {
		ip = inst.PublicIP
	}
	if ip != "" {
		if specHost, ok := res.Spec["host"].(map[string]interface{}); ok {
			if oldIP, _ := specHost["ip"].(string); oldIP != ip {
				specHost["ip"] = ip
				res.Spec["host"] = specHost
				modified = true
			}
		}
	}

	// Always update last_synced_at.
	res.Status["last_synced_at"] = now.Format(time.RFC3339)

	return modified
}

// --- Config parsing ---

type discoveryConfig struct {
	Enabled       bool
	Provider      string
	Interval      time.Duration
	DiscoverNodes bool // also discover cluster host nodes
	Match         matchConfig
	Defaults      defaultsConfig
}

type matchConfig struct {
	NamePatterns []string
}

type defaultsConfig struct {
	Kind   string
	Labels map[string]string
	Spec   map[string]interface{}
}

func parseDiscoveryConfig(spec models.JSONB) (*discoveryConfig, error) {
	disc, ok := spec["discovery"].(map[string]interface{})
	if !ok {
		return &discoveryConfig{Enabled: false}, nil
	}

	cfg := &discoveryConfig{
		Enabled:  true,
		Provider: "incus",
		Interval: 5 * time.Minute,
	}

	if enabled, ok := disc["enabled"].(bool); ok {
		cfg.Enabled = enabled
	}
	if provider, ok := disc["provider"].(string); ok {
		cfg.Provider = provider
	}
	if discoverNodes, ok := disc["discover_nodes"].(bool); ok {
		cfg.DiscoverNodes = discoverNodes
	}
	if intervalStr, ok := disc["interval"].(string); ok {
		if d, err := time.ParseDuration(intervalStr); err == nil {
			cfg.Interval = d
		}
	}

	// Parse match.
	if match, ok := disc["match"].(map[string]interface{}); ok {
		if patterns, ok := match["name_patterns"].([]interface{}); ok {
			for _, p := range patterns {
				if s, ok := p.(string); ok {
					cfg.Match.NamePatterns = append(cfg.Match.NamePatterns, s)
				}
			}
		}
	}

	// Parse defaults.
	if defaults, ok := disc["defaults"].(map[string]interface{}); ok {
		if kind, ok := defaults["kind"].(string); ok {
			cfg.Defaults.Kind = kind
		}
		if labels, ok := defaults["labels"].(map[string]interface{}); ok {
			cfg.Defaults.Labels = make(map[string]string, len(labels))
			for k, v := range labels {
				if s, ok := v.(string); ok {
					cfg.Defaults.Labels[k] = s
				}
			}
		}
		if spec, ok := defaults["spec"].(map[string]interface{}); ok {
			cfg.Defaults.Spec = spec
		}
	}

	if cfg.Provider == "" {
		return nil, fmt.Errorf("discovery.provider is required")
	}

	return cfg, nil
}

// filterInstances filters instances by match rules.
func filterInstances(instances []drivers.Instance, match matchConfig) []drivers.Instance {
	// No patterns means match all.
	if len(match.NamePatterns) == 0 {
		return instances
	}

	var result []drivers.Instance
	for _, inst := range instances {
		for _, pattern := range match.NamePatterns {
			if pattern == "*" {
				result = append(result, inst)
				break
			}
			matched, err := filepath.Match(pattern, inst.Name)
			if err == nil && matched {
				result = append(result, inst)
				break
			}
		}
	}
	return result
}

// inferInstanceType guesses instance type from instance data.
func inferInstanceType(inst drivers.Instance) string {
	// Default to container; VM detection could be based on labels or other metadata.
	if inst.Labels != nil {
		if t, ok := inst.Labels["type"]; ok {
			return t
		}
	}
	return "container"
}
