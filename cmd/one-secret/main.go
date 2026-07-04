package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/h2os/onesystem/pkg/secret"
	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "one-secret",
		Short: "OneSystem SOPS key management plugin",
		Long: `Manage Age keys, encrypt/decrypt strings and files using SOPS/Age.

This is a plugin for the 'one' CLI. Install to ~/.one/plugins/ or $PATH
to use as 'one secret <command>'.`,
	}

	rootCmd.AddCommand(newGenKeyCommand())
	rootCmd.AddCommand(newEncryptCommand())
	rootCmd.AddCommand(newDecryptCommand())
	rootCmd.AddCommand(newEncryptFileCommand())
	rootCmd.AddCommand(newDecryptFileCommand())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func newGenKeyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gen-key",
		Short: "Generate a new Age key pair",
		RunE: func(cmd *cobra.Command, args []string) error {
			outputFile, _ := cmd.Flags().GetString("output")
			if outputFile == "" {
				homeDir, err := os.UserHomeDir()
				if err != nil {
					return fmt.Errorf("failed to get home directory: %w", err)
				}
				outputFile = filepath.Join(homeDir, ".sops", "age", "keys.txt")
			}

			privateKey, publicKey, err := secret.GenerateAgeKey()
			if err != nil {
				return fmt.Errorf("failed to generate key: %w", err)
			}

			if err := secret.SaveAgeKey(privateKey, outputFile); err != nil {
				return fmt.Errorf("failed to save key: %w", err)
			}

			fmt.Printf("Age key generated: %s\n", outputFile)
			fmt.Printf("Public Key: %s\n\n", publicKey)
			fmt.Printf("Environment variable:\n")
			fmt.Printf("  export SOPS_AGE_RECIPIENTS=%s\n", publicKey)
			return nil
		},
	}
	cmd.Flags().StringP("output", "o", "", "Output file (default: ~/.sops/age/keys.txt)")
	return cmd
}

func newEncryptCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "encrypt <plaintext>",
		Short: "Encrypt a raw string",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := secret.NewManager()
			if err != nil {
				return err
			}
			encrypted, err := mgr.Encrypt(args[0])
			if err != nil {
				return err
			}
			fmt.Println(encrypted)
			return nil
		},
	}
}

func newDecryptCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "decrypt <ciphertext>",
		Short: "Decrypt a raw string",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := secret.NewManager()
			if err != nil {
				return err
			}
			decrypted, err := mgr.Decrypt(args[0])
			if err != nil {
				return err
			}
			fmt.Println(decrypted)
			return nil
		},
	}
}

func newEncryptFileCommand() *cobra.Command {
	var inPlace bool
	cmd := &cobra.Command{
		Use:   "encrypt-file <file>",
		Short: "Encrypt a YAML file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			filePath := args[0]
			content, err := os.ReadFile(filePath)
			if err != nil {
				return err
			}

			mgr, err := secret.NewManager()
			if err != nil {
				return err
			}

			encrypted, err := mgr.EncryptResourceFile(content)
			if err != nil {
				return err
			}

			if inPlace {
				if err := os.WriteFile(filePath, encrypted, 0600); err != nil {
					return err
				}
				fmt.Printf("File encrypted: %s\n", filePath)
			} else {
				fmt.Print(string(encrypted))
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&inPlace, "in-place", "i", false, "Edit file in place")
	return cmd
}

func newDecryptFileCommand() *cobra.Command {
	var inPlace bool
	cmd := &cobra.Command{
		Use:   "decrypt-file <file>",
		Short: "Decrypt a YAML file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			filePath := args[0]
			content, err := os.ReadFile(filePath)
			if err != nil {
				return err
			}

			mgr, err := secret.NewManager()
			if err != nil {
				return err
			}

			decrypted, err := mgr.DecryptResourceFile(content)
			if err != nil {
				return err
			}

			if inPlace {
				if err := os.WriteFile(filePath, decrypted, 0600); err != nil {
					return err
				}
				fmt.Printf("File decrypted: %s\n", filePath)
			} else {
				fmt.Print(string(decrypted))
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&inPlace, "in-place", "i", false, "Edit file in place")
	return cmd
}
