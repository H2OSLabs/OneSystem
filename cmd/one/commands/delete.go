package commands

import (
	"fmt"
	"os"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// NewDeleteCommand creates the delete command
func NewDeleteCommand() *cobra.Command {
	var filename string
	var namespace string

	cmd := &cobra.Command{
		Use:   "delete (<type> <name> | -f <file>)",
		Short: "Delete a resource",
		Long:  `Delete a resource by type and name, or from a file`,
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			var kind, name, resource string

			if filename != "" {
				// Read file
				data, err := os.ReadFile(filename)
				if err != nil {
					return fmt.Errorf("failed to read file: %w", err)
				}

				// Parse YAML/JSON
				var res map[string]interface{}
				if err := yaml.Unmarshal(data, &res); err != nil {
					return fmt.Errorf("failed to parse file: %w", err)
				}

				// Extract kind and name
				var ok bool
				kind, ok = res["kind"].(string)
				if !ok {
					return fmt.Errorf("resource must have a 'kind' field")
				}

				// Resolve kind to resource name
				resource, ok = models.KindToResource(kind)
				if !ok {
					return fmt.Errorf("unknown kind: %s", kind)
				}

				metadata, ok := res["metadata"].(map[string]interface{})
				if !ok {
					return fmt.Errorf("resource must have a 'metadata' field")
				}

				name, ok = metadata["name"].(string)
				if !ok {
					return fmt.Errorf("resource metadata must have a 'name' field")
				}
			} else {
				if len(args) < 2 {
					return fmt.Errorf("requires at least 2 arg(s), only received %d", len(args))
				}
				var err error
				resource, err = resolveResource(args[0])
				if err != nil {
					return err
				}
				kind = args[0]
				name = args[1]
			}

			// Load config
			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			// Create client
			client := ClientFactory(ctx.Server, ctx.AccessToken)
			activeNS := resolveActiveNamespace(ctx)
			if namespace != "" {
				activeNS = namespace
			}

			// Delete resource
			if err := client.DeleteResource(resource, name, activeNS); err != nil {
				return err
			}

			fmt.Printf("✓ Deleted %s/%s\n", kind, name)
			return nil
		},
	}

	cmd.Flags().StringVarP(&filename, "filename", "f", "", "Filename to delete")
	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (overrides active namespace)")
	return cmd
}
