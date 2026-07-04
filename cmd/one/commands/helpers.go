package commands

import (
	"fmt"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/models"
)

// resolveResource converts user input (e.g. "secret", "vm", "Secret")
// to the canonical lowercase resource name (e.g. "secrets", "vms").
// Returns an error if the input is not a recognised kind, resource, or alias.
func resolveResource(input string) (string, error) {
	if models.IsWildcard(input) {
		return "*", nil
	}
	resource, ok := models.ResolveAlias(input)
	if !ok {
		return "", fmt.Errorf("unknown resource type: %q (run 'one api-resources' for a list)", input)
	}
	return resource, nil
}

// resolveActiveNamespace returns the active namespace from the CLI context.
// Returns "" if no namespace is set (server will use the caller's personal namespace).
func resolveActiveNamespace(ctx *cli.Context) string {
	if ctx.Extra != nil {
		if ns, ok := ctx.Extra["namespace"].(string); ok {
			return ns
		}
	}
	return ""
}
