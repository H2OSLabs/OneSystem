package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/krm"
	"github.com/spf13/cobra"
)

// NewPatchCommand creates the patch command
func NewPatchCommand() *cobra.Command {
	var patchStr string
	var sets []string
	var filename string
	var namespace string

	cmd := &cobra.Command{
		Use:   "patch [type name] [-p patch] [--set key=val]... [-f file]",
		Short: "Update field(s) of a resource or local file",
		Long: `Update field(s) of a resource on the server or in a local YAML file.

Examples:
  # Update server resource
  one patch secret my-secret --set stringData.foo=bar

  # Update local file (preserves comments)
  one patch -f ./secret.yaml --set stringData.foo=bar
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if patchStr == "" && len(sets) == 0 {
				return fmt.Errorf("must specify either --patch or --set")
			}

			if filename != "" {
				if patchStr != "" {
					return fmt.Errorf("--patch (-p) is not supported in local file mode, use --set")
				}
				return runLocalPatch(filename, sets)
			}

			if len(args) < 2 {
				return fmt.Errorf("requires kind and name (or -f)")
			}

			return runServerPatch(args, patchStr, sets, namespace)
		},
	}

	cmd.Flags().StringVarP(&patchStr, "patch", "p", "", "JSON Patch string (Merge Patch)")
	cmd.Flags().StringSliceVar(&sets, "set", nil, "Set values (e.g. spec.replicas=3, metadata.labels.env=prod)")
	cmd.Flags().StringVarP(&filename, "filename", "f", "", "Path to local YAML file")
	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (overrides active namespace)")

	return cmd
}

func runLocalPatch(filename string, sets []string) error {
	node, err := krm.LoadYAML(filename)
	if err != nil {
		return fmt.Errorf("failed to load YAML: %w", err)
	}

	for _, s := range sets {
		parts := strings.SplitN(s, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid set format %s, expected key=value", s)
		}
		keyPath := parts[0]
		value := parts[1]
		if err := krm.SetField(node, keyPath, value); err != nil {
			return fmt.Errorf("failed to set %s: %w", keyPath, err)
		}
	}

	if err := krm.SaveYAML(filename, node); err != nil {
		return fmt.Errorf("failed to save YAML: %w", err)
	}

	fmt.Printf("✓ File %s patched\n", filename)
	return nil
}

func runServerPatch(args []string, patchStr string, sets []string, nsOverride string) error {
	resource, err := resolveResource(args[0])
	if err != nil {
		return err
	}
	kind := args[0]
	name := args[1]

	// Load config
	config, err := cli.LoadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	ctx, err := config.GetCurrentContext()
	if err != nil {
		return err
	}

	client := ClientFactory(ctx.Server, ctx.AccessToken)
	activeNS := resolveActiveNamespace(ctx)
	if nsOverride != "" {
		activeNS = nsOverride
	}

	// 1. Get existing resource
	existingRes, err := client.GetResource(resource, name, activeNS)
	if err != nil {
		return fmt.Errorf("failed to get resource: %w", err)
	}

	// 2. Apply patches
	if patchStr != "" {
		// JSON Merge Patch
		var patch map[string]interface{}
		if err := json.Unmarshal([]byte(patchStr), &patch); err != nil {
			return fmt.Errorf("failed to parse patch JSON: %w", err)
		}
		existingRes = mergeMap(existingRes, patch)
	}

	if len(sets) > 0 {
		// Apply simple set operations (dot notation)
		for _, s := range sets {
			parts := strings.SplitN(s, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("invalid set format %s, expected key=value", s)
			}
			keyPath := parts[0]
			value := parts[1]
			if err := setPath(existingRes, keyPath, value); err != nil {
				return fmt.Errorf("failed to set %s: %w", keyPath, err)
			}
		}
	}

	// 3. Update resource
	_, err = client.UpdateResource(resource, name, existingRes, activeNS)
	if err != nil {
		return fmt.Errorf("failed to update resource: %w", err)
	}

	fmt.Printf("✓ %s/%s patched\n", kind, name)
	return nil
}

// mergeMap and setPath helpers remain same...
func mergeMap(m, p map[string]interface{}) map[string]interface{} {
	for k, v := range p {
		if vMap, ok := v.(map[string]interface{}); ok {
			if mVal, exists := m[k]; exists {
				if mMap, ok := mVal.(map[string]interface{}); ok {
					m[k] = mergeMap(mMap, vMap)
					continue
				}
			}
		}
		m[k] = v
	}
	return m
}

func setPath(obj map[string]interface{}, path, valStr string) error {
	keys := strings.Split(path, ".")
	current := obj

	for i, key := range keys {
		if i == len(keys)-1 {
			current[key] = cleanValue(valStr)
		} else {
			if _, ok := current[key]; !ok {
				current[key] = make(map[string]interface{})
			}
			var ok bool
			current, ok = current[key].(map[string]interface{})
			if !ok {
				return fmt.Errorf("cannot set %s, parent %s is not a map", path, key)
			}
		}
	}
	return nil
}

func cleanValue(v string) interface{} {
	if v == "true" {
		return true
	}
	if v == "false" {
		return false
	}
	return v
}
