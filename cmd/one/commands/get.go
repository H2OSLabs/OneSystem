package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// NewGetCommand creates the get command
func NewGetCommand() *cobra.Command {
	var (
		output        string
		query         string
		allNamespaces bool
		namespace     string
	)

	cmd := &cobra.Command{
		Use:   "get <type> [name]",
		Short: "Get resources",
		Long: `Get one or more resources by type and optionally by name.

Supported types (Kind → aliases):
  Infra:     vm, container, ecs, machine/mach, bms, node/hn, incusinstance/ii
  Platform:  secret/sec, config/cfg, user, alloc
  Universal: doc, img, ds, art, lic
  Agent:     agt, session/rec
  AI:        aichannel/aic, aitoken/ait, aiquota/aiq
  Wildcard:  "*" (all kinds)

OneQL Query Syntax (-q):
  Filters are space-separated key:value pairs.

  Filter Types:
    - Metadata: owner:<id>, name:<name>
    - Labels:   label.<key>:<value>
    - Spec:     spec.<key><op><value>

  Operators: : (equal), != (not equal), >, >=, <, <=

  Examples:
    one get bms -q "label.env:demo"
    one get ait -q "label.oneapi.userRef:alice"
    one get aic -q "spec.type:1"
    one get "*" -q "label.role:worker" -A
`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resource, err := resolveResource(args[0])
			if err != nil {
				return err
			}
			var name string
			if len(args) > 1 {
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
			if allNamespaces {
				activeNS = "*"
			}

			var result interface{}

			if name != "" {
				// Get single resource
				result, err = client.GetResource(resource, name, activeNS)
				if err != nil {
					return err
				}
			} else if query != "" {
				// Search resources with OneQL
				result, err = client.SearchResources(resource, query, 1, 100, activeNS)
				if err != nil {
					return err
				}
			} else {
				// List resources
				result, err = client.ListResources(resource, 1, 100, activeNS)
				if err != nil {
					return err
				}
			}

			// Output result
			return printOutput(result, output)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "json", "Output format (json|yaml)")
	cmd.Flags().StringVarP(&query, "query", "q", "", "OneQL query string")
	cmd.Flags().BoolVarP(&allNamespaces, "all-namespaces", "A", false, "List resources across all namespaces (admin only)")
	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (overrides active namespace)")

	return cmd
}

func printOutput(data interface{}, format string) error {
	switch format {
	case "json":
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(data)
	case "yaml":
		encoder := yaml.NewEncoder(os.Stdout)
		defer encoder.Close()
		return encoder.Encode(data)
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}
