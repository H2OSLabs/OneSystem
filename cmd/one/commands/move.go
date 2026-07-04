package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewMoveCommand creates the move command: one move <kind> <name> --to <namespace>
func NewMoveCommand() *cobra.Command {
	var toNamespace string
	var fromNamespace string

	cmd := &cobra.Command{
		Use:   "move <type> <name>",
		Short: "Move a resource to a different namespace",
		Long: `Move a resource from its current namespace to a target namespace.

You must own (or be an admin of) the resource, and have editor or admin
role in the target namespace.

Examples:
  one move machine gpu-node-1 --to team-ml
  one move secret db-creds --from user-alice --to project-backend`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resource, err := resolveResource(args[0])
			if err != nil {
				return err
			}
			kind := args[0]
			name := args[1]

			if toNamespace == "" {
				return fmt.Errorf("--to <namespace> is required")
			}

			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			// Resolve from-namespace: flag > active context namespace
			if fromNamespace == "" {
				if ns, ok := ctx.Extra["namespace"]; ok {
					fromNamespace, _ = ns.(string)
				}
			}

			body := map[string]string{"to_namespace": toNamespace}
			if fromNamespace != "" {
				body["from_namespace"] = fromNamespace
			}

			payload, _ := json.Marshal(body)
			url := fmt.Sprintf("%s/api/v1/%s/%s/move", ctx.Server, resource, name)
			req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
			if err != nil {
				return fmt.Errorf("failed to build request: %w", err)
			}
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("request failed: %w", err)
			}
			defer resp.Body.Close()

			respBody, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("move failed (status %d): %s", resp.StatusCode, string(respBody))
			}

			var result map[string]interface{}
			json.Unmarshal(respBody, &result)

			from, _ := result["from_namespace"].(string)
			to, _ := result["to_namespace"].(string)
			fmt.Printf("[OK] %s/%s moved: %s → %s\n", kind, name, from, to)
			return nil
		},
	}

	cmd.Flags().StringVar(&toNamespace, "to", "", "Target namespace (required)")
	cmd.Flags().StringVar(&fromNamespace, "from", "", "Source namespace (optional, defaults to active namespace)")
	_ = cmd.MarkFlagRequired("to")

	return cmd
}
