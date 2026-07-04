package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/h2os/onesystem/cmd/one/commands"
	"github.com/spf13/cobra"
)

var (
	version = "v1.0.0"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "one",
		Short: "OneSystem CLI - Unified resource management tool",
		Long: `OneSystem CLI — 统一资源管理工具

管理基础设施、平台服务、AI 资源和业务应用的声明式 CLI。

资源类型 (Kind):
  Infra     VM, Container, ECS, Machine, BareMetalServer(bms), HostNode, IncusInstance
  Platform  Secret, Config, User, Allocation(alloc)
  Universal Document(doc), Image(img), Dataset(ds), Artifact(art), License(lic)
  Agent     AgentToken(agt), SessionRecording(session)
  AI        AIChannel(aic), AIToken(ait), AIQuota(aiq)

快速上手:
  one login -u admin                      # 登录
  one get vm                              # 列出虚拟机
  one apply -f resource.yaml              # 创建/更新资源
  one get aic                             # 列出 AI 通道
  one get ait -q "label.oneapi.userRef:alice"  # 查询用户的 AI Token
  one alloc create --resource bms/gpu-01 --amount 4 --unit A100-hour
  one agent list                          # 列出 Agent 节点
  one ssh <machine>                       # SSH 到节点

插件:
  将 one-<name> 二进制放到 ~/.one/plugins/ 或 $PATH 中即可使用:
  one secret gen-key                      # 调用 one-secret 插件`,
		Version: version,
	}

	// Core subcommands
	rootCmd.AddCommand(commands.NewLoginCommand())
	rootCmd.AddCommand(commands.NewLogoutCommand())
	rootCmd.AddCommand(commands.NewApplyCommand())
	rootCmd.AddCommand(commands.NewGetCommand())
	rootCmd.AddCommand(commands.NewDeleteCommand())
	rootCmd.AddCommand(commands.NewConfigCommand())
	rootCmd.AddCommand(commands.NewEditCommand())
	rootCmd.AddCommand(commands.NewPatchCommand())
	rootCmd.AddCommand(commands.NewLabelCommand())
	rootCmd.AddCommand(commands.NewSSHCommand())
	rootCmd.AddCommand(commands.NewWhoamiCommand())
	rootCmd.AddCommand(commands.NewUICommand())
	rootCmd.AddCommand(commands.NewNamespaceCommand())
	rootCmd.AddCommand(commands.NewMoveCommand())
	rootCmd.AddCommand(commands.NewAllocCommand())
	rootCmd.AddCommand(commands.NewPoolCommand())
	rootCmd.AddCommand(commands.NewAgentCommand())
	rootCmd.AddCommand(commands.NewPluginCommand())

	// Plugin discovery: unknown subcommands fallback to one-<name> binaries
	rootCmd.SilenceErrors = true
	if err := rootCmd.Execute(); err != nil {
		// If cobra can't find the subcommand, try plugin lookup
		if len(os.Args) > 1 && isUnknownCommandError(err, os.Args[1]) {
			if exitCode := execPlugin(os.Args[1], os.Args[2:]); exitCode >= 0 {
				os.Exit(exitCode)
			}
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// isUnknownCommandError checks if the error is cobra's "unknown command" error
func isUnknownCommandError(err error, subcmd string) bool {
	msg := err.Error()
	return strings.Contains(msg, "unknown command") ||
		strings.Contains(msg, fmt.Sprintf("unknown command %q", subcmd))
}

// execPlugin looks for one-<name> binary in ~/.one/plugins/ then $PATH, and exec's it.
// Returns the exit code if plugin found, or -1 if not found.
func execPlugin(name string, args []string) int {
	pluginName := "one-" + name
	if runtime.GOOS == "windows" {
		pluginName += ".exe"
	}

	// 1. Check ~/.one/plugins/
	if homeDir, err := os.UserHomeDir(); err == nil {
		pluginPath := filepath.Join(homeDir, ".one", "plugins", pluginName)
		if info, err := os.Stat(pluginPath); err == nil && !info.IsDir() {
			return runPlugin(pluginPath, args)
		}
	}

	// 2. Check $PATH
	if pluginPath, err := exec.LookPath(pluginName); err == nil {
		return runPlugin(pluginPath, args)
	}

	return -1 // not found
}

func runPlugin(pluginPath string, args []string) int {
	cmd := exec.Command(pluginPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "Error: plugin %s: %v\n", filepath.Base(pluginPath), err)
		return 1
	}
	return 0
}
