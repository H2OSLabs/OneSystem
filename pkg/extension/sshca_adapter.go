package extension

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"strings"

	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/h2os/onesystem/pkg/sshca"
)

// SSHCAAdapter subscribes to resource/namespace events and manages
// step-ca SSH CA configuration on target nodes.
//
// Coexists with TeleportAdapter: SSHCAAdapter triggers on label `sshca=true`,
// TeleportAdapter triggers on label `teleport=true`. Same node can have both.
type SSHCAAdapter struct {
	bus eventbus.Bus
	ca  sshca.CertAuthority
}

// NewSSHCAAdapter creates a new SSHCAAdapter.
func NewSSHCAAdapter(bus eventbus.Bus, ca sshca.CertAuthority) *SSHCAAdapter {
	return &SSHCAAdapter{bus: bus, ca: ca}
}

// Register subscribes to resource and namespace lifecycle events.
func (a *SSHCAAdapter) Register() error {
	if err := a.bus.Subscribe("resource.created", a.onResourceCreated); err != nil {
		return err
	}
	if err := a.bus.Subscribe("resource.deleted", a.onResourceDeleted); err != nil {
		return err
	}
	// namespace.member_added/removed: no-op for SSHCAAdapter.
	// RBAC is handled dynamically via AuthorizedPrincipalsCommand on the node,
	// which queries the API at SSH login time. No push needed.
	log.Printf("[SSHCAAdapter] Registered for resource events")
	return nil
}

// onResourceCreated handles new resources with label sshca=true.
// It generates a machine token and logs the node setup instructions.
// Actual node setup (sshd config, CA trust) is done by scripts/setup-node-stepca.sh
// which is pushed to the node via SSH or cloud-init.
func (a *SSHCAAdapter) onResourceCreated(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	labels := resource.GetLabels()
	if labels["sshca"] != "true" {
		return nil
	}

	kind := resource.Kind
	if !isSSHableKind(kind) {
		return nil
	}

	name := resource.GetName()
	namespace := resource.GetNamespace()

	// Generate a machine token for this node.
	// The token is used by AuthorizedPrincipalsCommand on the node
	// to query the OneSystem API for allowed principals.
	machineToken, err := generateMachineToken()
	if err != nil {
		log.Printf("[SSHCAAdapter] Failed to generate machine token for %s/%s: %v", kind, name, err)
		return fmt.Errorf("generate machine token: %w", err)
	}

	// Store the machine token in the resource's status for later retrieval.
	// The node setup script reads this token from the API.
	if resource.Status == nil {
		resource.Status = models.JSONB{}
	}
	resource.Status["machineToken"] = machineToken
	resource.Status["sshca"] = map[string]interface{}{
		"enabled": true,
		"status":  "pending_setup",
	}

	log.Printf("[SSHCAAdapter] Node %s/%s (namespace: %s) marked for step-ca setup. "+
		"Machine token generated. Run setup-node-stepca.sh on the node to complete.",
		kind, name, namespace)

	// Log instructions for manual setup (Phase 3.B)
	// In Phase 3.B+, this will be automated via SSH remote execution.
	hostname := ""
	if spec, ok := resource.Spec["hostname"].(string); ok {
		hostname = spec
	}
	if hostname != "" {
		log.Printf("[SSHCAAdapter] To setup node %s (%s):", name, hostname)
		log.Printf("[SSHCAAdapter]   scp scripts/setup-node-stepca.sh root@%s:/tmp/", hostname)
		log.Printf("[SSHCAAdapter]   ssh root@%s 'bash /tmp/setup-node-stepca.sh'", hostname)
	}

	return nil
}

// onResourceDeleted handles deletion of resources with label sshca=true.
func (a *SSHCAAdapter) onResourceDeleted(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	labels := resource.GetLabels()
	if labels["sshca"] != "true" {
		return nil
	}

	kind := resource.Kind
	if !isSSHableKind(kind) {
		return nil
	}

	name := resource.GetName()

	// Retrieve host cert serial from status for revocation
	if resource.Status != nil {
		if sshcaStatus, ok := resource.Status["sshca"].(map[string]interface{}); ok {
			if serial, ok := sshcaStatus["hostCertSerial"].(string); ok && serial != "" {
				log.Printf("[SSHCAAdapter] Node %s deleted. Host cert serial %s should be added to KRL.", name, serial)
				// TODO Phase 3.D: call ca.RevokeSSHCert and distribute KRL
			}
		}
	}

	log.Printf("[SSHCAAdapter] Node %s/%s deleted. sshd config on the node should be cleaned up manually or will become inactive.", kind, name)
	return nil
}

// isSSHableKind returns true for resource kinds that represent SSH-accessible nodes.
func isSSHableKind(kind string) bool {
	switch kind {
	case "BareMetalServer", "VM", "Machine", "HostNode", "ECS":
		return true
	}
	return false
}

// generateMachineToken creates a random 32-byte hex token for node authentication.
func generateMachineToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// MachineTokenFromResource extracts the machine token from a resource's status.
// Used by the principals endpoint to verify node identity.
func MachineTokenFromResource(resource *models.Resource) string {
	if resource.Status == nil {
		return ""
	}
	if token, ok := resource.Status["machineToken"].(string); ok {
		return token
	}
	return ""
}

// SSHCALabelEnabled checks if a resource has the sshca=true label.
func SSHCALabelEnabled(resource *models.Resource) bool {
	labels := resource.GetLabels()
	return strings.EqualFold(labels["sshca"], "true")
}
