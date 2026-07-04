package commands

import (
	"fmt"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewLogoutCommand creates the logout command
func NewLogoutCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Logout from OneSystem",
		Long:  `Remove current authentication context`,
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if config.CurrentContext == "" {
				return fmt.Errorf("not logged in")
			}

			contextName := config.CurrentContext
			ctxConfig, ok := config.Contexts[contextName]
			if !ok {
				return fmt.Errorf("current context %s not found", contextName)
			}

			// Attempt server-side logout
			// Note: We use the OneAuth URL from context if available
			_ = ctxConfig.OneAuthURL // OneAuth unified proxy handles logout

			// Create temporary client for logout
			// Since our cli.Client struct is tied to OneSystem API, we need a way to call OneAuth API.
			// Actually proper way is: CLI -> OneSystem API /logout -> OneAuth API /logout
			// But wait, the previous fix implemented OneSystem API /logout which calls OneAuth.
			// So we should call OneSystem API /api/v1/auth/logout.

			serverURL := ctxConfig.Server
			if serverURL == "" {
				serverURL = "https://one-system.h2os.cloud"
			}

			client := ClientFactory(serverURL, ctxConfig.AccessToken)

			clientId := ctxConfig.ClientID
			if clientId == "" {
				// Fallback to onesystem-cli if not in config (e.g. old config)
				clientId = "onesystem-cli"
			}

			fmt.Println("Logging out from server...")
			if err := client.Logout(ctxConfig.AccessToken, ctxConfig.RefreshToken, ctxConfig.SessionToken, clientId); err != nil {
				// We log warning but continue to clear local context
				fmt.Printf("Warning: Server-side logout failed: %v\n", err)
			}

			if err := config.DeleteContext(contextName); err != nil {
				return err
			}

			if err := cli.SaveConfig(config); err != nil {
				return fmt.Errorf("failed to save config: %w", err)
			}

			fmt.Printf("✓ Logged out from context: %s\n", contextName)
			return nil
		},
	}

	return cmd
}
