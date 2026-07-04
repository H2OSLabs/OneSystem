package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
)

func NewPluginCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plugin",
		Short: "Manage CLI plugins",
		Long: `Manage one-<name> CLI plugins.

Plugins are standalone binaries named one-<name> that extend the CLI.
They are discovered from:
  1. ~/.one/plugins/
  2. $PATH`,
	}

	cmd.AddCommand(newPluginListCommand())
	return cmd
}

func newPluginListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed plugins",
		Aliases: []string{"ls"},
		RunE: func(cmd *cobra.Command, args []string) error {
			plugins := discoverPlugins()
			if len(plugins) == 0 {
				fmt.Println("No plugins installed.")
				fmt.Println()
				fmt.Println("Install plugins by placing one-<name> binaries in ~/.one/plugins/ or $PATH")
				return nil
			}

			fmt.Printf("%-15s %s\n", "PLUGIN", "PATH")
			for _, p := range plugins {
				fmt.Printf("%-15s %s\n", p.name, p.path)
			}
			return nil
		},
	}
}

type pluginInfo struct {
	name string
	path string
}

func discoverPlugins() []pluginInfo {
	seen := map[string]bool{}
	var plugins []pluginInfo

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	prefix := "one-"

	// 1. ~/.one/plugins/
	if homeDir, err := os.UserHomeDir(); err == nil {
		pluginDir := filepath.Join(homeDir, ".one", "plugins")
		entries, _ := os.ReadDir(pluginDir)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			subcommand := strings.TrimPrefix(name, prefix)
			subcommand = strings.TrimSuffix(subcommand, ext)
			if subcommand == "" {
				continue
			}
			if !seen[subcommand] {
				seen[subcommand] = true
				plugins = append(plugins, pluginInfo{
					name: subcommand,
					path: filepath.Join(pluginDir, name),
				})
			}
		}
	}

	// 2. $PATH
	pathDirs := filepath.SplitList(os.Getenv("PATH"))
	for _, dir := range pathDirs {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			subcommand := strings.TrimPrefix(name, prefix)
			subcommand = strings.TrimSuffix(subcommand, ext)
			if subcommand == "" {
				continue
			}
			if !seen[subcommand] {
				// Verify it's actually executable
				fullPath := filepath.Join(dir, name)
				if _, err := exec.LookPath(fullPath); err == nil {
					seen[subcommand] = true
					plugins = append(plugins, pluginInfo{
						name: subcommand,
						path: fullPath,
					})
				}
			}
		}
	}

	return plugins
}
