package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/h2os/onesystem/pkg/agent"
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "onesystem-agent",
		Short: "OneSystem Node Agent — auto-register, manage SSH users, report status",
	}

	// --- install ---
	var serverURL, bootstrapToken, namespace string
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install and register agent on this node",
		Long: `Register this node with the OneSystem API Server, configure sshd for
certificate-based SSH, and install a systemd service for the agent.

Example:
  sudo onesystem-agent install \
    --server https://one-system.h2os.cloud \
    --token onesystem-bt-xxxx \
    --namespace team-a`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if serverURL == "" {
				return fmt.Errorf("--server is required")
			}
			if bootstrapToken == "" {
				return fmt.Errorf("--token is required")
			}
			return agent.Install(serverURL, bootstrapToken, namespace)
		},
	}
	installCmd.Flags().StringVar(&serverURL, "server", "", "OneSystem API Server URL (required)")
	installCmd.Flags().StringVar(&bootstrapToken, "token", "", "Bootstrap token for registration (required)")
	installCmd.Flags().StringVar(&namespace, "namespace", "", "Namespace to register the node in")

	// --- run ---
	var configPath string
	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Run the agent (heartbeat + task polling)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := agent.LoadConfig(configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			a := agent.New(cfg)

			// Handle graceful shutdown
			sigChan := make(chan os.Signal, 1)
			signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
			go func() {
				<-sigChan
				log.Println("[agent] Received shutdown signal")
				a.Stop()
			}()

			return a.Run()
		},
	}
	runCmd.Flags().StringVar(&configPath, "config", agent.DefaultConfigPath, "Path to agent config file")

	// --- uninstall ---
	uninstallCmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall agent from this node",
		Run: func(cmd *cobra.Command, args []string) {
			agent.Uninstall()
		},
	}

	// --- version ---
	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print agent version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("onesystem-agent v%s\n", agent.Version)
		},
	}

	// --- status ---
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show agent status and node info",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := agent.LoadConfig(agent.DefaultConfigPath)
			if err != nil {
				fmt.Printf("Agent not installed or config missing: %v\n", err)
				os.Exit(1)
			}
			hw := agent.CollectHardwareInfo()
			fmt.Printf("OneSystem Agent v%s\n", agent.Version)
			fmt.Printf("  Server:    %s\n", cfg.Server)
			fmt.Printf("  Node:      %s\n", cfg.NodeName)
			fmt.Printf("  Namespace: %s\n", cfg.Namespace)
			fmt.Printf("  Hostname:  %s\n", hw.Hostname)
			fmt.Printf("  CPU:       %s (%d cores)\n", hw.CPU, hw.CPUCores)
			fmt.Printf("  Memory:    %d MB\n", hw.MemoryMB)
			fmt.Printf("  Disk:      %d GB\n", hw.DiskGB)
			fmt.Printf("  OS:        %s\n", hw.OS)
			fmt.Printf("  Kernel:    %s\n", hw.Kernel)
			if hw.GPU != "" {
				fmt.Printf("  GPU:       %s\n", hw.GPU)
			}
		},
	}

	root.AddCommand(installCmd, runCmd, uninstallCmd, versionCmd, statusCmd)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
