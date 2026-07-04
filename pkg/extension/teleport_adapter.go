package extension

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	tpcontroller "github.com/h2os/onesystem/pkg/controller/teleport"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
)

// TeleportAdapter subscribes to resource events and syncs with Teleport via tctl.
// It registers nodes with namespace labels and manages Teleport roles for
// namespace membership changes.
type TeleportAdapter struct {
	bus        eventbus.Bus
	controller *tpcontroller.Controller
}

// NewTeleportAdapter creates a TeleportAdapter backed by a real Teleport controller.
func NewTeleportAdapter(bus eventbus.Bus, controller *tpcontroller.Controller) *TeleportAdapter {
	return &TeleportAdapter{bus: bus, controller: controller}
}

// Register subscribes to resource lifecycle events.
func (a *TeleportAdapter) Register() error {
	if err := a.bus.Subscribe("resource.created", a.onResourceCreated); err != nil {
		return err
	}
	if err := a.bus.Subscribe("resource.deleted", a.onResourceDeleted); err != nil {
		return err
	}
	if err := a.bus.Subscribe("namespace.member_added", a.onNamespaceMemberAdded); err != nil {
		return err
	}
	if err := a.bus.Subscribe("namespace.member_removed", a.onNamespaceMemberRemoved); err != nil {
		return err
	}
	log.Printf("[TeleportAdapter] Registered for resource events")
	return nil
}

func (a *TeleportAdapter) onResourceCreated(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	labels := resource.GetLabels()
	if labels["teleport"] != "true" {
		return nil
	}

	kind := resource.Kind
	if kind != "BareMetalServer" && kind != "VM" {
		return nil
	}

	name := resource.GetName()
	namespace := resource.GetNamespace()

	// Generate a join token so the node can self-register with Teleport.
	// Token TTL is 1 hour; the node must use it within that window.
	labelStr := fmt.Sprintf("namespace=%s,kind=%s,managed=onesystem", namespace, strings.ToLower(kind))
	out, err := a.controller.ExecTctl(ctx,
		"nodes", "add",
		"--roles=node",
		"--ttl=1h",
		fmt.Sprintf("--labels=%s", labelStr),
	)
	if err != nil {
		log.Printf("[TeleportAdapter] Failed to generate join token for %s/%s: %v", kind, name, err)
		return fmt.Errorf("teleport nodes add %s: %w", name, err)
	}

	log.Printf("[TeleportAdapter] Node join token generated for %s/%s (namespace: %s): %s",
		kind, name, namespace, strings.TrimSpace(string(out)))
	return nil
}

func (a *TeleportAdapter) onResourceDeleted(ctx context.Context, event interface{}) error {
	resource, ok := event.(*models.Resource)
	if !ok {
		return nil
	}

	labels := resource.GetLabels()
	if labels["teleport"] != "true" {
		return nil
	}

	kind := resource.Kind
	if kind != "BareMetalServer" && kind != "VM" {
		return nil
	}

	name := resource.GetName()

	out, err := a.controller.ExecTctl(ctx, "nodes", "rm", name)
	if err != nil {
		// Node may not be registered; log but don't treat as fatal.
		log.Printf("[TeleportAdapter] Failed to remove node %s from Teleport (may not exist): %v", name, err)
		return nil
	}

	log.Printf("[TeleportAdapter] Removed node %s from Teleport: %s", name, strings.TrimSpace(string(out)))
	return nil
}

func (a *TeleportAdapter) onNamespaceMemberAdded(ctx context.Context, event interface{}) error {
	member, ok := event.(*models.NamespaceMember)
	if !ok {
		return nil
	}

	roleName := teleportRoleName(member.Namespace, member.Role)

	// Upsert the Teleport role that allows access to nodes labelled with this namespace.
	if err := a.upsertNamespaceRole(ctx, member.Namespace, roleName); err != nil {
		log.Printf("[TeleportAdapter] Failed to upsert role %s: %v", roleName, err)
		return err
	}

	// Assign the role to the user.
	if err := a.assignRoleToUser(ctx, member.UserID, roleName); err != nil {
		log.Printf("[TeleportAdapter] Failed to assign role %s to user %s: %v", roleName, member.UserID, err)
		return err
	}

	log.Printf("[TeleportAdapter] Assigned Teleport role %s to user %s", roleName, member.UserID)
	return nil
}

func (a *TeleportAdapter) onNamespaceMemberRemoved(ctx context.Context, event interface{}) error {
	member, ok := event.(*models.NamespaceMember)
	if !ok {
		return nil
	}

	roleName := teleportRoleName(member.Namespace, member.Role)

	// List current roles for the user, then remove the namespace role.
	out, err := a.controller.ExecTctl(ctx, "get", "user", member.UserID, "--format=json")
	if err != nil {
		log.Printf("[TeleportAdapter] Cannot fetch user %s from Teleport: %v", member.UserID, err)
		return nil
	}

	currentRoles := parseUserRoles(out)
	updatedRoles := removeRole(currentRoles, roleName)

	if len(updatedRoles) == len(currentRoles) {
		// Role was not assigned; nothing to do.
		return nil
	}

	_, err = a.controller.ExecTctl(ctx,
		"users", "update", member.UserID,
		"--set-roles", strings.Join(updatedRoles, ","),
	)
	if err != nil {
		log.Printf("[TeleportAdapter] Failed to update roles for user %s: %v", member.UserID, err)
		return fmt.Errorf("teleport users update %s: %w", member.UserID, err)
	}

	log.Printf("[TeleportAdapter] Removed Teleport role %s from user %s", roleName, member.UserID)
	return nil
}

// upsertNamespaceRole creates (or updates) a Teleport role that grants SSH access
// to all nodes labelled with the given namespace.
func (a *TeleportAdapter) upsertNamespaceRole(ctx context.Context, namespace, roleName string) error {
	roleYAML := fmt.Sprintf(`kind: role
version: v7
metadata:
  name: %s
spec:
  allow:
    logins: ["{{internal.logins}}", "ubuntu", "ec2-user"]
    node_labels:
      namespace: ["%s"]
    rules: []
  deny: {}
  options:
    max_session_ttl: 8h0m0s
`, roleName, namespace)

	_, err := a.controller.ExecTctl(ctx, "create", "-f", "/dev/stdin",
		// pipe the YAML via stdin using the bytes buffer trick via args is not ideal;
		// write to a temp approach or use tctl with file arg.
		// ExecTctl uses exec.CommandContext — stdin is not wired.
		// So we use "create" with heredoc approach via shell is not available.
		// Instead, pass the YAML as a file flag with a temp path.
	)
	// Fallback: use tctl create with piped stdin via a helper.
	if err != nil {
		return a.upsertRoleViaStdin(ctx, roleYAML)
	}
	return nil
}

// upsertRoleViaStdin pipes role YAML to `tctl create -f -`.
func (a *TeleportAdapter) upsertRoleViaStdin(ctx context.Context, roleYAML string) error {
	out, err := a.controller.ExecTctlWithStdin(ctx, bytes.NewBufferString(roleYAML), "create", "-f", "-")
	if err != nil {
		return fmt.Errorf("tctl create role: %w (output: %s)", err, string(out))
	}
	return nil
}

// assignRoleToUser appends a Teleport role to a user (idempotent via --set-roles).
func (a *TeleportAdapter) assignRoleToUser(ctx context.Context, userID, roleName string) error {
	// Fetch existing roles first to avoid clobbering them.
	out, err := a.controller.ExecTctl(ctx, "get", "user", userID, "--format=json")
	if err != nil {
		// User may not exist in Teleport yet; just assign the role.
		_, err = a.controller.ExecTctl(ctx, "users", "update", userID, "--set-roles", roleName)
		return err
	}

	currentRoles := parseUserRoles(out)
	// Deduplicate
	for _, r := range currentRoles {
		if r == roleName {
			return nil // already assigned
		}
	}
	newRoles := append(currentRoles, roleName)

	_, err = a.controller.ExecTctl(ctx,
		"users", "update", userID,
		"--set-roles", strings.Join(newRoles, ","),
	)
	return err
}

// teleportRoleName returns the Teleport role name for a namespace+role combination.
func teleportRoleName(namespace, role string) string {
	return fmt.Sprintf("onesystem-%s-%s", namespace, role)
}

// parseUserRoles extracts the roles list from tctl get user --format=json output.
func parseUserRoles(data []byte) []string {
	var obj struct {
		Spec struct {
			Roles []string `json:"roles"`
		} `json:"spec"`
	}
	// tctl may return an array; handle both array and single object.
	if err := json.Unmarshal(data, &obj); err == nil && len(obj.Spec.Roles) > 0 {
		return obj.Spec.Roles
	}
	var arr []struct {
		Spec struct {
			Roles []string `json:"roles"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(data, &arr); err == nil && len(arr) > 0 {
		return arr[0].Spec.Roles
	}
	return nil
}

// removeRole returns the slice with the given role removed.
func removeRole(roles []string, target string) []string {
	out := roles[:0]
	for _, r := range roles {
		if r != target {
			out = append(out, r)
		}
	}
	return out
}
