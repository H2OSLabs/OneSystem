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

// NewNamespaceCommand creates the namespace management command
func NewNamespaceCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "ns",
		Aliases: []string{"namespace"},
		Short:   "Manage namespaces for resource isolation",
	}

	cmd.AddCommand(newNsCreateCommand())
	cmd.AddCommand(newNsListCommand())
	cmd.AddCommand(newNsGetCommand())
	cmd.AddCommand(newNsDeleteCommand())
	cmd.AddCommand(newNsAddMemberCommand())
	cmd.AddCommand(newNsRemoveMemberCommand())
	cmd.AddCommand(newNsUseCommand())

	return cmd
}

func newNsCreateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "create <name>",
		Short: "Create a new namespace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			body, _ := json.Marshal(map[string]string{"name": args[0]})
			req, _ := http.NewRequest("POST", ctx.Server+"/api/v1/namespaces", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to create namespace: %v", err)
			}
			defer resp.Body.Close()

			respBody, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusCreated {
				return fmt.Errorf("failed to create namespace (status %d): %s", resp.StatusCode, string(respBody))
			}

			fmt.Printf("[OK] Namespace '%s' created\n", args[0])
			return nil
		},
	}
}

func newNsListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List namespaces you have access to",
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			req, _ := http.NewRequest("GET", ctx.Server+"/api/v1/namespaces", nil)
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to list namespaces: %v", err)
			}
			defer resp.Body.Close()

			var result struct {
				Items []struct {
					Name    string `json:"name"`
					Owner   string `json:"owner"`
					Members []struct {
						UserID string `json:"user_id"`
						Role   string `json:"role"`
					} `json:"members"`
				} `json:"items"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				return fmt.Errorf("failed to parse response: %v", err)
			}

			if len(result.Items) == 0 {
				fmt.Println("No namespaces found")
				return nil
			}

			// Get current namespace from config
			currentNs := ""
			if ns, ok := ctx.Extra["namespace"]; ok {
				currentNs, _ = ns.(string)
			}

			fmt.Printf("%-20s %-15s %-10s %s\n", "NAME", "OWNER", "MEMBERS", "")
			for _, ns := range result.Items {
				marker := ""
				if ns.Name == currentNs {
					marker = " (active)"
				}
				fmt.Printf("%-20s %-15s %-10d%s\n", ns.Name, ns.Owner, len(ns.Members), marker)
			}
			return nil
		},
	}
}

func newNsGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Get namespace details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			req, _ := http.NewRequest("GET", ctx.Server+"/api/v1/namespaces/"+args[0], nil)
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to get namespace: %v", err)
			}
			defer resp.Body.Close()

			respBody, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("namespace not found: %s", string(respBody))
			}

			var ns struct {
				Name    string `json:"name"`
				Owner   string `json:"owner"`
				Members []struct {
					UserID string `json:"user_id"`
					Role   string `json:"role"`
				} `json:"members"`
			}
			json.Unmarshal(respBody, &ns)

			fmt.Printf("Namespace: %s\n", ns.Name)
			fmt.Printf("Owner:     %s\n", ns.Owner)
			fmt.Printf("Members:\n")
			for _, m := range ns.Members {
				fmt.Printf("  - %s (%s)\n", m.UserID, m.Role)
			}
			return nil
		},
	}
}

func newNsAddMemberCommand() *cobra.Command {
	var role string
	cmd := &cobra.Command{
		Use:   "add-member <namespace> <user-id>",
		Short: "Add a member to a namespace",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			body, _ := json.Marshal(map[string]string{
				"user_id": args[1],
				"role":    role,
			})
			req, _ := http.NewRequest("POST", ctx.Server+"/api/v1/namespaces/"+args[0]+"/members", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to add member: %v", err)
			}
			defer resp.Body.Close()

			respBody, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("failed to add member (status %d): %s", resp.StatusCode, string(respBody))
			}

			fmt.Printf("[OK] Added %s to namespace %s with role %s\n", args[1], args[0], role)
			return nil
		},
	}
	cmd.Flags().StringVar(&role, "role", "viewer", "Member role (viewer, editor, admin)")
	return cmd
}

func newNsRemoveMemberCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove-member <namespace> <user-id>",
		Short: "Remove a member from a namespace",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			req, _ := http.NewRequest("DELETE", ctx.Server+"/api/v1/namespaces/"+args[0]+"/members/"+args[1], nil)
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to remove member: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusNoContent {
				respBody, _ := io.ReadAll(resp.Body)
				return fmt.Errorf("failed to remove member (status %d): %s", resp.StatusCode, string(respBody))
			}

			fmt.Printf("[OK] Removed %s from namespace %s\n", args[1], args[0])
			return nil
		},
	}
}

func newNsDeleteCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a namespace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}
			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			req, _ := http.NewRequest("DELETE", ctx.Server+"/api/v1/namespaces/"+args[0], nil)
			req.Header.Set("Authorization", "Bearer "+ctx.AccessToken)

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to delete namespace: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusNoContent {
				respBody, _ := io.ReadAll(resp.Body)
				return fmt.Errorf("failed (status %d): %s", resp.StatusCode, string(respBody))
			}

			fmt.Printf("[OK] Namespace '%s' deleted\n", args[0])
			return nil
		},
	}
}

func newNsUseCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "use <name>",
		Short: "Switch the active namespace for subsequent commands",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return err
			}

			// Get current context name
			ctxName := config.CurrentContext
			ctx, ok := config.Contexts[ctxName]
			if !ok {
				return fmt.Errorf("context %s not found", ctxName)
			}

			// Store namespace in the extra field
			if ctx.Extra == nil {
				ctx.Extra = make(map[string]interface{})
			}
			ctx.Extra["namespace"] = args[0]
			config.Contexts[ctxName] = ctx

			if err := config.Save(); err != nil {
				return fmt.Errorf("failed to save config: %v", err)
			}

			fmt.Printf("[OK] Active namespace set to '%s'\n", args[0])
			return nil
		},
	}
}
