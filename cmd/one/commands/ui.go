package commands

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/tui"
	"github.com/spf13/cobra"
)

// NewUICommand creates the ui command
func NewUICommand() *cobra.Command {
	return &cobra.Command{
		Use:   "ui",
		Short: "Launch the OneSystem TUI",
		Run: func(cmd *cobra.Command, args []string) {
			// Load config
			config, err := cli.LoadConfig()
			if err != nil {
				fmt.Fprintf(cmd.OutOrStderr(), "Failed to load config: %v\n", err)
				os.Exit(1)
			}

			ctx, err := config.GetCurrentContext()
			if err != nil {
				fmt.Fprintf(cmd.OutOrStderr(), "Failed to get current context: %v\n", err)
				os.Exit(1)
			}

			client := cli.NewClient(ctx.Server, ctx.AccessToken)

			p := tea.NewProgram(tui.NewModel(client))
			if _, err := p.Run(); err != nil {
				fmt.Printf("Alas, there's been an error: %v", err)
				os.Exit(1)
			}
		},
	}
}
