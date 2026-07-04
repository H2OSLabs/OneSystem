package commands

import (
	"encoding/json"
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
)

// NewConfigCommand creates the config command
func NewConfigCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage CLI configuration and contexts",
		Long: `Manage the OneSystem CLI configuration, including viewing settings,
listing contexts, and switching between active contexts.`,
	}

	cmd.AddCommand(newConfigViewCommand())
	cmd.AddCommand(newConfigGetContextsCommand())
	cmd.AddCommand(newConfigUseContextCommand())
	cmd.AddCommand(newConfigSetContextCommand())

	return cmd
}

func newConfigViewCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "view",
		Short: "View current configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := cli.LoadConfig()
			if err != nil {
				return err
			}

			// Mask tokens for security
			maskedCfg := *cfg
			maskedContexts := make(map[string]cli.Context)
			for name, ctx := range cfg.Contexts {
				maskedCtx := ctx
				if len(maskedCtx.AccessToken) > 10 {
					maskedCtx.AccessToken = maskedCtx.AccessToken[:5] + "..." + maskedCtx.AccessToken[len(maskedCtx.AccessToken)-5:]
				} else if maskedCtx.AccessToken != "" {
					maskedCtx.AccessToken = "***"
				}
				if len(maskedCtx.RefreshToken) > 10 {
					maskedCtx.RefreshToken = maskedCtx.RefreshToken[:5] + "..." + maskedCtx.RefreshToken[len(maskedCtx.RefreshToken)-5:]
				} else if maskedCtx.RefreshToken != "" {
					maskedCtx.RefreshToken = "***"
				}
				if len(maskedCtx.SessionToken) > 10 {
					maskedCtx.SessionToken = maskedCtx.SessionToken[:5] + "..." + maskedCtx.SessionToken[len(maskedCtx.SessionToken)-5:]
				} else if maskedCtx.SessionToken != "" {
					maskedCtx.SessionToken = "***"
				}
				maskedContexts[name] = maskedCtx
			}
			maskedCfg.Contexts = maskedContexts

			data, err := json.MarshalIndent(maskedCfg, "", "  ")
			if err != nil {
				return err
			}

			fmt.Fprintln(cmd.OutOrStdout(), string(data))
			return nil
		},
	}
}

func newConfigGetContextsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get-contexts",
		Short: "List available contexts",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := cli.LoadConfig()
			if err != nil {
				return err
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 3, ' ', 0)
			fmt.Fprintln(w, "CURRENT\tNAME\tSERVER\tUSER")

			// Sort contexts for stable output
			var names []string
			for name := range cfg.Contexts {
				names = append(names, name)
			}
			sort.Strings(names)

			for _, name := range names {
				ctx := cfg.Contexts[name]
				current := ""
				if name == cfg.CurrentContext {
					current = "*"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", current, name, ctx.Server, ctx.User)
			}
			w.Flush()
			return nil
		},
	}
}

func newConfigUseContextCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "use-context [name]",
		Short: "Switch to a different context",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			contextName := args[0]
			cfg, err := cli.LoadConfig()
			if err != nil {
				return err
			}

			if _, ok := cfg.Contexts[contextName]; !ok {
				return fmt.Errorf("context '%s' not found", contextName)
			}

			cfg.CurrentContext = contextName
			if err := cli.SaveConfig(cfg); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Switched to context '%s'\n", contextName)
			return nil
		},
	}
}

func newConfigSetContextCommand() *cobra.Command {
	var server, oneauthURL, user, contextName string

	cmd := &cobra.Command{
		Use:   "set-context [name]",
		Short: "Create or update a context",
		Long: `Create or update a context. If name is not provided, it maps to "default".
Note: This command sets connection URLs and user preference.
Authentication tokens are managed via 'one login'.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				contextName = args[0]
			}
			if contextName == "" {
				contextName = "default"
			}

			cfg, err := cli.LoadConfig()
			if err != nil {
				return err
			}

			ctx, ok := cfg.Contexts[contextName]
			if !ok {
				ctx = cli.Context{}
			}

			if server != "" {
				ctx.Server = server
			}
			if oneauthURL != "" {
				ctx.OneAuthURL = oneauthURL
			}
			if user != "" {
				ctx.User = user
			}

			cfg.Contexts[contextName] = ctx
			if cfg.CurrentContext == "" {
				cfg.CurrentContext = contextName
			}

			if err := cli.SaveConfig(cfg); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Context '%s' updated.\n", contextName)
			return nil
		},
	}

	cmd.Flags().StringVar(&server, "server", "", "OneSystem API Server URL")
	cmd.Flags().StringVar(&oneauthURL, "oneauth-url", "", "OneAuth URL (e.g. https://one-auth.h2os.cloud)")
	cmd.Flags().StringVar(&user, "user", "", "User name (for identification)")

	return cmd
}
