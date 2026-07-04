package commands

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// NewApplyCommand creates the apply command
func NewApplyCommand() *cobra.Command {
	var filename string
	var namespace string

	cmd := &cobra.Command{
		Use:   "apply -f <file>",
		Short: "Apply a configuration to a resource",
		Long: `Create or update resources from a YAML/JSON file (upsert semantics).
Supports glob patterns, directories, and multi-resource files.

Examples:
  one apply -f vm.yaml                     # 创建/更新单个资源
  one apply -f resources/*.yaml            # 批量应用（glob）
  one apply -f ai-tokens/ -n ai-prod       # 目录下所有文件，指定命名空间
  one apply -f channel.yaml                # 上架 AI 通道 (AIChannel)
  one apply -f batch-tokens.yaml           # 批量分配 AI Token (AIToken)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Collect all patterns
			var patterns []string
			if filename != "" {
				patterns = append(patterns, filename)
			}
			patterns = append(patterns, args...)

			if len(patterns) == 0 {
				return fmt.Errorf("filename is required (use -f flag)")
			}

			// Expand globs
			var files []string
			for _, p := range patterns {
				matches, err := filepath.Glob(p)
				if err != nil {
					return fmt.Errorf("failed to glob pattern %s: %w", p, err)
				}
				if len(matches) == 0 {
					files = append(files, p)
				} else {
					files = append(files, matches...)
				}
			}

			// Expand directories
			var expandedFiles []string
			for _, f := range files {
				info, err := os.Stat(f)
				if err == nil && info.IsDir() {
					err := filepath.Walk(f, func(path string, info os.FileInfo, err error) error {
						if err != nil {
							return err
						}
						if !info.IsDir() {
							ext := strings.ToLower(filepath.Ext(path))
							if ext == ".yaml" || ext == ".yml" || ext == ".json" {
								expandedFiles = append(expandedFiles, path)
							}
						}
						return nil
					})
					if err != nil {
						fmt.Printf("Warning: failed to walk directory %s: %v\n", f, err)
					}
				} else {
					expandedFiles = append(expandedFiles, f)
				}
			}
			files = expandedFiles

			// De-duplicate files
			uniqueFiles := make([]string, 0, len(files))
			seen := make(map[string]bool)
			for _, f := range files {
				if !seen[f] {
					uniqueFiles = append(uniqueFiles, f)
					seen[f] = true
				}
			}
			files = uniqueFiles

			if len(files) == 0 {
				return fmt.Errorf("no input files found")
			}

			// Prompt if multiple files
			if len(files) > 1 {
				fmt.Printf("About to apply configuration from %d files:\n", len(files))
				for _, f := range files {
					fmt.Printf(" - %s\n", f)
				}
				fmt.Print("Proceed? [y/N]: ")
				reader := bufio.NewReader(os.Stdin)
				response, _ := reader.ReadString('\n')
				response = strings.TrimSpace(strings.ToLower(response))
				if response != "y" && response != "yes" {
					fmt.Println("Aborted.")
					return nil
				}
			}

			// Load config
			config, err := cli.LoadConfig()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			ctx, err := config.GetCurrentContext()
			if err != nil {
				return err
			}

			// Resolve effective namespace:
			// Priority: -n flag > active namespace in config > (let server decide)
			effectiveNS := namespace
			if effectiveNS == "" {
				if ns, ok := ctx.Extra["namespace"]; ok {
					effectiveNS, _ = ns.(string)
				}
			}

			// Create client
			apiClient := ClientFactory(ctx.Server, ctx.AccessToken)

			// Apply each file
			for _, file := range files {
				if err := applyFile(apiClient, file, effectiveNS); err != nil {
					fmt.Printf("x Failed to apply %s: %v\n", file, err)
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&filename, "filename", "f", "", "Filename to apply (supports wildcards)")
	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (overrides YAML metadata.namespace and active namespace)")
	cmd.MarkFlagRequired("filename")

	return cmd
}

func applyFile(c cli.ClientInterface, filename string, namespace string) error {
	// Read file
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	// Parse YAML/JSON
	var resource map[string]interface{}
	if err := yaml.Unmarshal(data, &resource); err != nil {
		return fmt.Errorf("failed to parse file: %w", err)
	}

	// Extract kind and name
	kind, ok := resource["kind"].(string)
	if !ok {
		return fmt.Errorf("resource must have a 'kind' field")
	}

	// Resolve kind to resource name
	resName, ok := models.KindToResource(kind)
	if !ok {
		return fmt.Errorf("unknown kind: %s", kind)
	}

	metadata, ok := resource["metadata"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("resource must have a 'metadata' field")
	}

	name, ok := metadata["name"].(string)
	if !ok {
		return fmt.Errorf("resource metadata must have a 'name' field")
	}

	// Inject namespace into metadata if provided via flag (overrides YAML value)
	if namespace != "" {
		metadata["namespace"] = namespace
		resource["metadata"] = metadata
	}

	// Resolve the effective namespace for the lookup:
	// use the flag/injected namespace, or fall back to what's in metadata
	lookupNS := namespace
	if lookupNS == "" {
		if ns, ok := metadata["namespace"].(string); ok {
			lookupNS = ns
		}
	}

	// Try to get existing resource (namespace-scoped if specified)
	existing, err := c.GetResource(resName, name, lookupNS)

	var result map[string]interface{}
	if err != nil || existing == nil {
		// Create new resource
		result, err = c.CreateResource(resName, resource, lookupNS)
		if err != nil {
			return fmt.Errorf("failed to create resource: %w", err)
		}
		ns := getNamespaceLabel(resource, namespace)
		fmt.Printf("✓ Created %s/%s%s\n", kind, name, ns)
	} else {
		// Update existing resource
		result, err = c.UpdateResource(resName, name, resource, lookupNS)
		if err != nil {
			return fmt.Errorf("failed to update resource: %w", err)
		}
		ns := getNamespaceLabel(resource, namespace)
		fmt.Printf("✓ Updated %s/%s%s\n", kind, name, ns)
	}

	// Print result
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

// getNamespaceLabel returns " (namespace: <ns>)" if namespace is set, otherwise "".
func getNamespaceLabel(resource map[string]interface{}, flagNS string) string {
	if flagNS != "" {
		return fmt.Sprintf(" (namespace: %s)", flagNS)
	}
	if meta, ok := resource["metadata"].(map[string]interface{}); ok {
		if ns, ok := meta["namespace"].(string); ok && ns != "" {
			return fmt.Sprintf(" (namespace: %s)", ns)
		}
	}
	return ""
}
