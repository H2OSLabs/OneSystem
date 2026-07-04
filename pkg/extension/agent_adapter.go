package extension

import (
	"context"
	"log"

	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/models"
)

// TaskDispatcher is the interface for dispatching tasks to agent nodes.
// Implemented by handlers.AgentTaskStore.
type TaskDispatcher interface {
	AddTask(nodeName string, taskType string, params map[string]string) string
}

// AgentAdapter subscribes to namespace member events and dispatches
// ensure_user / delete_user tasks to agent-managed nodes in the namespace.
type AgentAdapter struct {
	bus       eventbus.Bus
	taskStore TaskDispatcher
	repo      *db.ResourceRepository
}

// NewAgentAdapter creates a new AgentAdapter.
func NewAgentAdapter(bus eventbus.Bus, taskStore TaskDispatcher, repo *db.ResourceRepository) *AgentAdapter {
	return &AgentAdapter{
		bus:       bus,
		taskStore: taskStore,
		repo:      repo,
	}
}

// Register subscribes to namespace member added/removed events.
func (a *AgentAdapter) Register() error {
	if err := a.bus.Subscribe("namespace.member_added", a.onMemberAdded); err != nil {
		return err
	}
	if err := a.bus.Subscribe("namespace.member_removed", a.onMemberRemoved); err != nil {
		return err
	}
	log.Println("[AgentAdapter] Registered for namespace member events")
	return nil
}

func (a *AgentAdapter) onMemberAdded(ctx context.Context, event interface{}) error {
	member, ok := event.(*models.NamespaceMember)
	if !ok {
		return nil
	}

	// Resolve user identifier to username
	username := a.resolveUsername(member.UserID)
	if username == "" {
		log.Printf("[AgentAdapter] Cannot resolve username for user_id %s, skipping", member.UserID)
		return nil
	}

	// Find all BareMetalServer resources with label agent=true in this namespace
	nodes := a.findAgentNodes(member.Namespace)
	if len(nodes) == 0 {
		return nil
	}

	for _, node := range nodes {
		taskID := a.taskStore.AddTask(node, "ensure_user", map[string]string{
			"username": username,
		})
		log.Printf("[AgentAdapter] Dispatched ensure_user task %s for user %s to node %s (namespace: %s)",
			taskID, username, node, member.Namespace)
	}
	return nil
}

func (a *AgentAdapter) onMemberRemoved(ctx context.Context, event interface{}) error {
	member, ok := event.(*models.NamespaceMember)
	if !ok {
		return nil
	}

	username := a.resolveUsername(member.UserID)
	if username == "" {
		log.Printf("[AgentAdapter] Cannot resolve username for user_id %s, skipping", member.UserID)
		return nil
	}

	nodes := a.findAgentNodes(member.Namespace)
	if len(nodes) == 0 {
		return nil
	}

	for _, node := range nodes {
		taskID := a.taskStore.AddTask(node, "delete_user", map[string]string{
			"username": username,
		})
		log.Printf("[AgentAdapter] Dispatched delete_user task %s for user %s to node %s (namespace: %s)",
			taskID, username, node, member.Namespace)
	}
	return nil
}

// findAgentNodes returns the names of BareMetalServer resources with label agent=true in the given namespace.
func (a *AgentAdapter) findAgentNodes(namespace string) []string {
	result, err := a.repo.List("BareMetalServer", map[string]interface{}{
		"namespace": namespace,
		"agent":     "true",
	}, 1, 1000)
	if err != nil {
		log.Printf("[AgentAdapter] Failed to list agent nodes in namespace %s: %v", namespace, err)
		return nil
	}

	var names []string
	for _, res := range result.Items {
		name := res.GetName()
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// resolveUsername resolves a user ID to a username.
// The user_id may be a OneAuth UUID; we look up the User resource to find the name.
func (a *AgentAdapter) resolveUsername(userID string) string {
	user, err := a.repo.FindUserByIdentifier(userID)
	if err != nil {
		// If not found as a User resource, use the userID directly as username
		// (it may already be a username string).
		return userID
	}
	return user.GetName()
}
