package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// NewEditCommand creates the edit command
func NewEditCommand() *cobra.Command {
	var filename string
	var namespace string

	cmd := &cobra.Command{
		Use:   "edit [type name] [-f file]",
		Short: "Edit a resource or local file",
		Long: `Edit a resource on the server or a local YAML file using the default editor.
		
Examples:
  # Edit server resource
  one edit secret my-secret
  
  # Edit local file
  one edit -f ./secret.yaml
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if filename != "" {
				// Local File Mode
				return runLocalEdit(filename)
			}

			// Server Mode
			if len(args) < 2 {
				return fmt.Errorf("requires kind and name (or -f)")
			}
			return runServerEdit(args, namespace)
		},
	}

	cmd.Flags().StringVarP(&filename, "filename", "f", "", "Path to local YAML file")
	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (overrides active namespace)")

	return cmd
}

func runLocalEdit(filename string) error {
	return OpenEditor(filename)
}

func runServerEdit(args []string, nsOverride string) error {
	resource, err := resolveResource(args[0])
	if err != nil {
		return err
	}
	kind := args[0]
	name := args[1]

	// Load config
	config, err := cli.LoadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	ctx, err := config.GetCurrentContext()
	if err != nil {
		return err
	}

	client := ClientFactory(ctx.Server, ctx.AccessToken)
	activeNS := resolveActiveNamespace(ctx)
	if nsOverride != "" {
		activeNS = nsOverride
	}

	// 1. Get existing resource
	existingRes, err := client.GetResource(resource, name, activeNS)
	if err != nil {
		return fmt.Errorf("failed to get resource: %w", err)
	}

	// 2. Convert to YAML for editing
	yamlBytes, err := yaml.Marshal(existingRes)
	if err != nil {
		return fmt.Errorf("failed to marshal resource to YAML: %w", err)
	}

	// 3. Write to temp file
	tmpFile, err := os.CreateTemp("", fmt.Sprintf("one-edit-%s-%s-*.yaml", kind, name))
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name()) // clean up

	if _, err := tmpFile.Write(yamlBytes); err != nil {
		tmpFile.Close()
		return fmt.Errorf("failed to write to temp file: %w", err)
	}
	tmpFile.Close()

	// 4. Open editor
	if err := OpenEditor(tmpFile.Name()); err != nil {
		return err
	}

	// 5. Read back modified content
	updatedData, err := os.ReadFile(tmpFile.Name())
	if err != nil {
		return fmt.Errorf("failed to read temp file: %w", err)
	}

	// 6. Compare/Validate (simple check if content changed)
	if string(updatedData) == string(yamlBytes) {
		fmt.Println("Edit cancelled, no changes made.")
		return nil
	}

	// 7. Parse modified YAML
	var updatedResource map[string]interface{}
	if err := yaml.Unmarshal(updatedData, &updatedResource); err != nil {
		return fmt.Errorf("failed to parse modified YAML: %w", err)
	}

	// 8. Update resource
	updatedResource["kind"] = kind
	if meta, ok := updatedResource["metadata"].(map[string]interface{}); ok {
		meta["name"] = name
		updatedResource["metadata"] = meta
	}

	_, err = client.UpdateResource(resource, name, updatedResource, activeNS)
	if err != nil {
		return fmt.Errorf("failed to update resource: %w", err)
	}

	fmt.Printf("✓ %s/%s edited\n", kind, name)
	return nil
}

var OpenEditor = func(path string) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		if isWindows() {
			editor = "notepad"
		} else {
			editor = "vi"
		}
	}

	fmt.Printf("Opening %s for editing...\n", path)
	cmdEdit := exec.Command(editor, path)
	cmdEdit.Stdin = os.Stdin
	cmdEdit.Stdout = os.Stdout
	cmdEdit.Stderr = os.Stderr

	if err := cmdEdit.Run(); err != nil {
		return fmt.Errorf("failed to run editor: %w", err)
	}
	return nil
}

func isWindows() bool {
	return filepath.Separator == '\\'
}
