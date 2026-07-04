package commands

import (
	"fmt"
	"time"

	"github.com/h2os/onesystem/pkg/auth"
	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewWhoamiCommand creates the whoami command
func NewWhoamiCommand() *cobra.Command {
	var verbose bool

	cmd := &cobra.Command{
		Use:   "whoami",
		Short: "Display current user information",
		Long:  `Show information about the currently logged-in user`,
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			ctx, err := config.GetCurrentContext()
			if err != nil {
				return fmt.Errorf("not logged in: %w", err)
			}

			if ctx.AccessToken == "" {
				return fmt.Errorf("not logged in. Please run 'one login' first")
			}

			// Try API server first (returns role info)
			var userID, email, phone, name, role string
			if ctx.Server != "" {
				apiClient := cli.NewClient(ctx.Server, ctx.AccessToken)
				me, err := apiClient.GetMe()
				if err == nil {
					userID = me.Sub
					email = me.Email
					phone = me.Phone
					name = me.Name
					role = me.Role
				}
			}

			// Fallback to OneAuth if API server didn't return info
			if userID == "" && ctx.OneAuthURL != "" {
				authClient := auth.NewClient(ctx.OneAuthURL)

				// Try to get full user profile from /userinfo endpoint
				userInfo, err := authClient.GetUserInfo(ctx.AccessToken)
				if err == nil {
					userID = userInfo.Sub
					email = userInfo.Email
					phone = userInfo.GetPhone()
					name = userInfo.Name
				} else {
					// Fallback to token verification
					userInfo, err := authClient.VerifyToken(ctx.AccessToken)
					if err == nil {
						userID = userInfo.Sub
						email = userInfo.Email
						phone = userInfo.GetPhone()
					}
				}
			}

			// Default role
			if role == "" {
				role = "user"
			}

			// Display user information
			fmt.Printf("User:        %s\n", ctx.User)
			if userID != "" {
				fmt.Printf("User ID:     %s\n", userID)
			}
			if name != "" {
				fmt.Printf("Name:        %s\n", name)
			}
			if email != "" {
				fmt.Printf("Email:       %s\n", email)
			} else {
				fmt.Printf("Email:       -\n")
			}
			if phone != "" {
				fmt.Printf("Phone:       %s\n", phone)
			} else {
				fmt.Printf("Phone:       -\n")
			}
			fmt.Printf("Role:        %s\n", role)
			fmt.Printf("Context:     %s\n", config.CurrentContext)
			fmt.Printf("Server:      %s\n", ctx.Server)
			fmt.Printf("OneAuth:     %s\n", ctx.OneAuthURL)
			fmt.Printf("Client ID:   %s\n", ctx.ClientID)

			// Token expiration
			if ctx.ExpiresAt > 0 {
				expiresAt := time.Unix(ctx.ExpiresAt, 0)
				remaining := time.Until(expiresAt)
				if remaining > 0 {
					fmt.Printf("Token:       valid (expires in %s)\n", remaining.Round(time.Second))
				} else {
					fmt.Printf("Token:       expired (%s ago)\n", (-remaining).Round(time.Second))
				}
			} else {
				fmt.Println("Token:       unknown expiration")
			}

			// Show if refresh token is available
			if ctx.RefreshToken != "" {
				fmt.Println("Refresh:     available")
			} else {
				fmt.Println("Refresh:     not available")
			}

			// Verbose mode: show more details
			if verbose {
				fmt.Println("\n--- Verbose Info ---")
				if ctx.ExpiresAt > 0 {
					fmt.Printf("Expires At:  %s\n", time.Unix(ctx.ExpiresAt, 0).Format(time.RFC3339))
				}
				if ctx.SessionToken != "" {
					fmt.Println("Session:     available")
				}
			}

			return nil
		},
	}

	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Show verbose information")

	return cmd
}
