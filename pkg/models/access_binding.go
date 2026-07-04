package models

import (
	"encoding/json"
	"fmt"
)

// AccessBindingSpec defines fine-grained RBAC rules for Teleport role assignment.
// It maps a Subject (user / group) to a Role on a set of Resources matched by label.
//
// Design note — two RBAC layers coexist in OneSystem:
//
//  1. Namespace RBAC (pkg/handlers/namespace.go + pkg/db/namespace_repo.go)
//     • Enforced on every resource CRUD request.
//     • Roles: viewer / editor / admin per namespace.
//     • Identity key: NamespaceMember.UserID = OneAuth UUID.
//
//  2. AccessBinding (this file) + Policy Engine (pkg/policy/engine.go)
//     • NOT enforced on CRUD; consumed by Teleport Adapter for SSH role sync.
//     • Allows label-based, cross-namespace bindings (e.g. "user X → admin on
//       all Machines with label env=gpu") that namespace-level RBAC cannot express.
//     • Identity key: Subject.Name MUST be the OneAuth UUID (sub claim).
//       Passing a username, email, or phone will cause policy evaluation to fail.
//
// AccessBinding is an internal platform resource (kind = "AccessBinding").
// It is NOT registered in models.kindRegistry and is not manageable via the CLI.
// Create/delete it directly via the resource API:
//
//	POST /api/v1/accessbindings   (body: kind=AccessBinding resource)
type AccessBindingSpec struct {
	Subject  Subject        `json:"subject"`
	Resource ResourceTarget `json:"resource"`
	Role     RoleRef        `json:"role"`
}

type Subject struct {
	Kind string `json:"kind"` // "User" or "Group"
	// Name MUST be the OneAuth UUID (OIDC sub claim) for the binding to be evaluated
	// correctly by the Policy Engine. Usernames, emails, and phone numbers are NOT accepted.
	Name string `json:"name"` // e.g., "550e8400-e29b-41d4-a716-446655440000"
}

type ResourceTarget struct {
	Kind        string            `json:"kind"`                  // e.g., "Machine"
	MatchLabels map[string]string `json:"matchLabels,omitempty"` // e.g., {"env": "gpu"}
}

type RoleRef struct {
	Name string `json:"name"` // e.g., "admin", "viewer"
}

// AccessBinding is a helper wrapper around Resource to provide type-safe access to Spec.
type AccessBinding struct {
	*Resource
	Spec AccessBindingSpec `json:"spec"`
}

// NewAccessBinding creates a generic Resource from an AccessBindingSpec.
func NewAccessBinding(name string, spec AccessBindingSpec) (*Resource, error) {
	specBytes, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}

	var specMap map[string]interface{}
	if err := json.Unmarshal(specBytes, &specMap); err != nil {
		return nil, err
	}

	return &Resource{
		Kind: "AccessBinding",
		Metadata: JSONB{
			"name": name,
		},
		Spec: specMap,
	}, nil
}

// ParseAccessBinding parses a generic Resource into a typed AccessBinding.
func ParseAccessBinding(r *Resource) (*AccessBinding, error) {
	if r.Kind != "AccessBinding" {
		return nil, fmt.Errorf("resource kind is %s, expected AccessBinding", r.Kind)
	}

	specBytes, err := json.Marshal(r.Spec)
	if err != nil {
		return nil, err
	}

	var spec AccessBindingSpec
	if err := json.Unmarshal(specBytes, &spec); err != nil {
		return nil, err
	}

	return &AccessBinding{
		Resource: r,
		Spec:     spec,
	}, nil
}
