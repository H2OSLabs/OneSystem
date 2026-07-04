package commands

import (
	"fmt"
	"strings"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/krm"
	"github.com/spf13/cobra"
)

// NewLabelCommand creates the label command
func NewLabelCommand() *cobra.Command {
	var overwrite bool
	var filename string
	var namespace string

	cmd := &cobra.Command{
		Use:   "label [type name] [key=value] [key-]... [-f file]",
		Short: "Update the labels on a resource or local file",
		Long: `Update the labels on a resource in the server or a local YAML file.

Examples:
  # Update server resource
  one label secret my-secret env=prod

  # Update local file (preserves comments)
  one label -f ./secret.yaml env=prod
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if filename != "" {
				// Local File Mode
				return runLocalLabel(filename, args)
			}

			// Server Mode
			if len(args) < 3 {
				return fmt.Errorf("requires kind, name and label changes (or -f and label changes)")
			}
			return runServerLabel(args, overwrite, namespace)
		},
	}

	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "Overwrite existing labels (Server mode only)")
	cmd.Flags().StringVarP(&filename, "filename", "f", "", "Path to local YAML file")
	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (overrides active namespace)")

	return cmd
}

func runLocalLabel(filename string, args []string) error {
	node, err := krm.LoadYAML(filename)
	if err != nil {
		return fmt.Errorf("failed to load YAML: %w", err)
	}

	for _, change := range args {
		if strings.HasSuffix(change, "-") {
			// Remove
			key := strings.TrimSuffix(change, "-")
			if err := krm.RemoveLabel(node, key); err != nil {
				return err
			}
		} else if strings.Contains(change, "=") {
			// Set
			parts := strings.SplitN(change, "=", 2)
			if err := krm.SetLabel(node, parts[0], parts[1]); err != nil {
				return err
			}
		} else {
			return fmt.Errorf("invalid label spec: %s", change)
		}
	}

	if err := krm.SaveYAML(filename, node); err != nil {
		return fmt.Errorf("failed to save YAML: %w", err)
	}

	fmt.Printf("✓ File %s labeled\n", filename)
	return nil
}

func runServerLabel(args []string, overwrite bool, nsOverride string) error {
	resource, err := resolveResource(args[0])
	if err != nil {
		return err
	}
	kind := args[0]
	name := args[1]
	labelChanges := args[2:]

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

	// 2. Prepare metadata.labels
	metadata, ok := existingRes["metadata"].(map[string]interface{})
	if !ok {
		metadata = make(map[string]interface{})
		existingRes["metadata"] = metadata
	}

	labels, ok := metadata["labels"].(map[string]interface{})
	if !ok {
		labels = make(map[string]interface{}) // initialize if empty
	}

	// 3. Apply changes (Map based)
	for _, change := range labelChanges {
		if strings.HasSuffix(change, "-") {
			key := strings.TrimSuffix(change, "-")
			if _, exists := labels[key]; !exists {
				fmt.Printf("label %q not found\n", key)
			}
			delete(labels, key)
		} else if strings.Contains(change, "=") {
			parts := strings.SplitN(change, "=", 2)
			key := parts[0]
			val := parts[1]

			if _, exists := labels[key]; exists && !overwrite {
				return fmt.Errorf("label %q already exists (use --overwrite to force)", key)
			}
			labels[key] = val
		} else {
			return fmt.Errorf("invalid label spec: %s", change)
		}
	}

	metadata["labels"] = labels
	existingRes["metadata"] = metadata

	// 4. Update resource
	_, err = client.UpdateResource(resource, name, existingRes, activeNS)
	if err != nil {
		return fmt.Errorf("failed to update resource: %w", err)
	}

	fmt.Printf("✓ %s/%s labeled\n", kind, name)
	return nil
}
