package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewPoolCommand creates the pool command group.
func NewPoolCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pool",
		Short: "Manage resource pools",
		Long:  "View and manage resource pools. Pools are namespaces with auto-discovery enabled.",
	}

	cmd.AddCommand(newPoolListCommand())
	cmd.AddCommand(newPoolGetCommand())

	return cmd
}

// newPoolListCommand lists all resource pools.
func newPoolListCommand() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all resource pools",
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			client := ClientFactory(ctx.Server, ctx.AccessToken)

			// Search for pool configs across all namespaces.
			result, err := client.SearchResources("configs", "label.respool.type:pool-config", 1, 100, "*")
			if err != nil {
				return fmt.Errorf("failed to list pools: %w", err)
			}

			return printOutput(result, output)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "json", "Output format (json|yaml)")
	return cmd
}

// newPoolGetCommand shows details of a resource pool.
func newPoolGetCommand() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "get <pool-namespace>",
		Short: "Get pool details and its resources",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			poolNS := args[0]

			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			client := ClientFactory(ctx.Server, ctx.AccessToken)

			// Get pool config.
			poolConfig, err := client.GetResource("configs", "pool-config", poolNS)
			if err != nil {
				return fmt.Errorf("failed to get pool config: %w", err)
			}

			// List resources in this pool namespace.
			resources, err := client.ListResources("incusinstances", 1, 100, poolNS)
			if err != nil {
				return fmt.Errorf("failed to list pool resources: %w", err)
			}

			// Combine output.
			combined := map[string]interface{}{
				"pool":      poolConfig,
				"resources": resources,
			}

			if output == "json" {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				return encoder.Encode(combined)
			}
			return printOutput(combined, output)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "json", "Output format (json|yaml)")
	return cmd
}
