package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewAgentCommand creates the agent command group.
func NewAgentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Manage OneSystem agent nodes",
		Long:  "Commands for managing agent nodes: create bootstrap tokens, execute remote commands, and list nodes.",
	}

	cmd.AddCommand(newAgentCreateTokenCommand())
	cmd.AddCommand(newAgentExecCommand())
	cmd.AddCommand(newAgentListCommand())

	return cmd
}

// --- create-token ---

func newAgentCreateTokenCommand() *cobra.Command {
	var namespace string
	var ttl string

	cmd := &cobra.Command{
		Use:   "create-token",
		Short: "Create an agent bootstrap token",
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			// Fallback to active namespace from context
			if namespace == "" {
				namespace = resolveActiveNamespace(ctx)
			}

			// Use direct HTTP call since this is an agent-specific endpoint
			reqBody := map[string]string{
				"namespace": namespace,
				"ttl":       ttl,
			}
			bodyBytes, _ := json.Marshal(reqBody)

			httpReq, err := http.NewRequest("POST", ctx.Server+"/api/v1/agent/tokens", strings.NewReader(string(bodyBytes)))
			if err != nil {
				return err
			}
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("Authorization", "Bearer "+ctx.AccessToken)

			resp, err := http.DefaultClient.Do(httpReq)
			if err != nil {
				return fmt.Errorf("request failed: %w", err)
			}
			defer resp.Body.Close()

			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusCreated {
				return fmt.Errorf("failed to create token (status %d): %s", resp.StatusCode, string(body))
			}

			var result map[string]interface{}
			json.Unmarshal(body, &result)

			fmt.Printf("Bootstrap Token: %s\n", result["token"])
			fmt.Printf("Namespace:       %s\n", result["namespace"])
			fmt.Printf("Expires At:      %s\n", result["expires_at"])
			fmt.Println()
			fmt.Println("Use this token to install an agent:")
			fmt.Printf("  onesystem-agent install --server %s --token %s", ctx.Server, result["token"])
			if namespace != "" {
				fmt.Printf(" --namespace %s", namespace)
			}
			fmt.Println()

			return nil
		},
	}

	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Namespace for the agent node")
	cmd.Flags().StringVar(&ttl, "ttl", "1h", "Token time-to-live (e.g. 1h, 24h)")

	return cmd
}

// --- exec ---

func newAgentExecCommand() *cobra.Command {
	var timeout string

	cmd := &cobra.Command{
		Use:   "exec <node> -- <command...>",
		Short: "Execute a command on a remote agent node",
		Long:  "Execute a command on a remote agent node via the OneSystem API server.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			node := args[0]

			// Find the command after "--"
			var command string
			dashIdx := cmd.ArgsLenAtDash()
			if dashIdx >= 0 && dashIdx < len(args) {
				command = strings.Join(args[dashIdx:], " ")
			} else if len(args) > 1 {
				command = strings.Join(args[1:], " ")
			}

			if command == "" {
				return fmt.Errorf("command is required (use -- to separate): one agent exec <node> -- <command>")
			}

			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			reqBody := map[string]string{
				"command": command,
			}
			if timeout != "" {
				reqBody["timeout"] = timeout
			}
			bodyBytes, _ := json.Marshal(reqBody)

			httpReq, err := http.NewRequest("POST",
				ctx.Server+"/api/v1/agent/"+node+"/exec",
				strings.NewReader(string(bodyBytes)))
			if err != nil {
				return err
			}
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("Authorization", "Bearer "+ctx.AccessToken)

			resp, err := http.DefaultClient.Do(httpReq)
			if err != nil {
				return fmt.Errorf("request failed: %w", err)
			}
			defer resp.Body.Close()

			body, _ := io.ReadAll(resp.Body)

			var result map[string]interface{}
			json.Unmarshal(body, &result)

			if resp.StatusCode == http.StatusGatewayTimeout {
				return fmt.Errorf("agent did not respond in time (task_id: %v)", result["task_id"])
			}

			if resp.StatusCode != http.StatusOK {
				output, _ := result["output"].(string)
				if output != "" {
					fmt.Fprint(os.Stderr, output)
				}
				return fmt.Errorf("command failed (status: %v): %v", result["status"], result["error"])
			}

			// Print the command output
			output, _ := result["output"].(string)
			fmt.Print(output)

			return nil
		},
	}

	cmd.Flags().StringVar(&timeout, "timeout", "30s", "Command execution timeout (e.g. 30s, 5m)")

	return cmd
}

// --- list ---

func newAgentListCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List agent nodes",
		Aliases: []string{"ls"},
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

			// List BareMetalServers across all namespaces
			result, err := client.ListResources("baremetalservers", 1, 1000, "*")
			if err != nil {
				return fmt.Errorf("failed to list nodes: %w", err)
			}

			// Extract items
			items, ok := result["items"].([]interface{})
			if !ok || len(items) == 0 {
				fmt.Println("No agent nodes found.")
				return nil
			}

			// Filter for agent=true and print table
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tIP\tSTATUS\tLAST HEARTBEAT\tCPU\tMEM\tAGENT VERSION")

			for _, item := range items {
				res, ok := item.(map[string]interface{})
				if !ok {
					continue
				}

				// Check agent=true label
				metadata, _ := res["metadata"].(map[string]interface{})
				labels, _ := metadata["labels"].(map[string]interface{})
				if labels["agent"] != "true" {
					continue
				}

				name, _ := metadata["name"].(string)

				spec, _ := res["spec"].(map[string]interface{})
				hostname, _ := spec["hostname"].(string)

				status, _ := res["status"].(map[string]interface{})
				phase, _ := status["phase"].(string)
				lastHB, _ := status["lastHeartbeat"].(string)
				agentVersion, _ := status["agent_version"].(string)

				// Format last heartbeat as relative time
				lastHBFmt := lastHB
				if lastHB != "" {
					if t, err := time.Parse(time.RFC3339, lastHB); err == nil {
						ago := time.Since(t).Round(time.Second)
						lastHBFmt = fmt.Sprintf("%s ago", ago)
					}
				}

				// CPU and Memory
				cpuPct, _ := status["cpu_percent"].(float64)
				memTotal, _ := status["memory_total_mb"].(float64)
				memUsed, _ := status["memory_used_mb"].(float64)

				cpuStr := fmt.Sprintf("%.1f%%", cpuPct)
				memStr := ""
				if memTotal > 0 {
					memStr = fmt.Sprintf("%.0f/%.0fMB", memUsed, memTotal)
				}

				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					name, hostname, phase, lastHBFmt, cpuStr, memStr, agentVersion)
			}
			w.Flush()

			return nil
		},
	}

	return cmd
}
