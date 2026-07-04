package models

import "strings"

// KindInfo defines the mapping between a resource Kind (PascalCase),
// its REST resource name (lowercase), and CLI aliases.
//
// This follows the Kubernetes GVK/GVR pattern:
//   - Kind:     PascalCase, used in YAML body and DB storage (e.g. "Secret")
//   - Resource: lowercase (optionally plural), used in API routes (e.g. "secrets")
//   - Aliases:  convenience names accepted by the CLI (e.g. "sec")
type KindInfo struct {
	Kind     string   // PascalCase: "Secret", "VM", "BareMetalServer"
	Resource string   // lowercase:  "secrets", "vms", "baremetalservers"
	Aliases  []string // CLI aliases: ["secret","sec"], ["vm"], ["bms"]
}

// kindRegistry is the authoritative list of supported resource kinds.
var kindRegistry = []KindInfo{
	{Kind: "Secret", Resource: "secrets", Aliases: []string{"secret", "sec"}},
	{Kind: "VM", Resource: "vms", Aliases: []string{"vm"}},
	{Kind: "Container", Resource: "containers", Aliases: []string{"container"}},
	{Kind: "Machine", Resource: "machines", Aliases: []string{"machine", "mach"}},
	{Kind: "BareMetalServer", Resource: "baremetalservers", Aliases: []string{"baremetalserver", "bms"}},
	{Kind: "Config", Resource: "configs", Aliases: []string{"config", "cfg"}},
	{Kind: "HostNode", Resource: "hostnodes", Aliases: []string{"hostnode", "node", "hn"}},
	{Kind: "IncusInstance", Resource: "incusinstances", Aliases: []string{"incusinstance", "ii"}},
	{Kind: "ECS", Resource: "ecs", Aliases: []string{}},
	{Kind: "User", Resource: "users", Aliases: []string{"user"}},
	{Kind: "Allocation", Resource: "allocations", Aliases: []string{"alloc"}},

	// Universal Resource Management (Phase 3 — Layer A)
	{Kind: "Document", Resource: "documents", Aliases: []string{"doc"}},
	{Kind: "Image", Resource: "images", Aliases: []string{"img"}},
	{Kind: "Dataset", Resource: "datasets", Aliases: []string{"ds"}},
	{Kind: "Artifact", Resource: "artifacts", Aliases: []string{"art"}},
	{Kind: "License", Resource: "licenses", Aliases: []string{"lic"}},

	// Agent
	{Kind: "AgentToken", Resource: "agenttokens", Aliases: []string{"agt"}},
	{Kind: "SessionRecording", Resource: "sessionrecordings", Aliases: []string{"session", "rec"}},

	// AI Resource Management (OneAPI Integration)
	{Kind: "AIChannel", Resource: "aichannels", Aliases: []string{"aichannel", "aic"}},
	{Kind: "AIToken", Resource: "aitokens", Aliases: []string{"aitoken", "ait"}},
	{Kind: "AIQuota", Resource: "aiquotas", Aliases: []string{"aiquota", "aiq"}},
}

// Pre-built lookup maps, initialised at package init time.
var (
	resourceToKind  map[string]string // "secrets" → "Secret"
	kindToResource  map[string]string // "Secret" → "secrets"
	aliasToResource map[string]string // "secret" → "secrets", "bms" → "baremetalservers"
	validKinds      map[string]bool   // "Secret" → true (case-sensitive)
)

func init() {
	resourceToKind = make(map[string]string, len(kindRegistry))
	kindToResource = make(map[string]string, len(kindRegistry))
	aliasToResource = make(map[string]string, len(kindRegistry)*3)
	validKinds = make(map[string]bool, len(kindRegistry))

	for _, info := range kindRegistry {
		resourceToKind[info.Resource] = info.Kind
		kindToResource[info.Kind] = info.Resource
		validKinds[info.Kind] = true

		// Resource name itself is also a valid alias
		aliasToResource[info.Resource] = info.Resource
		// lowercase Kind is also a valid alias
		aliasToResource[strings.ToLower(info.Kind)] = info.Resource
		for _, alias := range info.Aliases {
			aliasToResource[alias] = info.Resource
		}
	}
}

// ResourceToKind converts a lowercase resource name to its PascalCase Kind.
// Returns ("", false) if the resource is not registered.
func ResourceToKind(resource string) (string, bool) {
	kind, ok := resourceToKind[resource]
	return kind, ok
}

// KindToResource converts a PascalCase Kind to its lowercase resource name.
// Returns ("", false) if the kind is not registered.
func KindToResource(kind string) (string, bool) {
	resource, ok := kindToResource[kind]
	return resource, ok
}

// ResolveAlias converts any user input (alias, resource name, Kind) to
// the canonical lowercase resource name.
// Returns ("", false) if no match is found.
func ResolveAlias(input string) (string, bool) {
	// Try exact match first (for resource names and pre-registered aliases)
	if resource, ok := aliasToResource[input]; ok {
		return resource, true
	}
	// Try lowercased input (handles "Secret" → "secret" → "secrets")
	if resource, ok := aliasToResource[strings.ToLower(input)]; ok {
		return resource, true
	}
	return "", false
}

// IsValidKind returns true if the kind is a registered PascalCase Kind.
// This is a case-sensitive check: "Secret" → true, "secret" → false.
func IsValidKind(kind string) bool {
	return validKinds[kind]
}

// IsWildcard returns true for the special wildcard kind selector "*".
func IsWildcard(input string) bool {
	return input == "*"
}

// AllKinds returns a copy of all registered KindInfo entries.
func AllKinds() []KindInfo {
	result := make([]KindInfo, len(kindRegistry))
	copy(result, kindRegistry)
	return result
}
