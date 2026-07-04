package commands

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/models"
	"github.com/spf13/cobra"
)

// NewAllocCommand creates the allocation management command.
// allocNamespace is set by the persistent -n flag on the alloc parent command.
var allocNamespace string

func NewAllocCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "alloc",
		Aliases: []string{"allocation"},
		Short:   "Manage resource allocations",
	}

	cmd.PersistentFlags().StringVarP(&allocNamespace, "namespace", "n", "", "Target namespace (overrides active namespace)")

	cmd.AddCommand(newAllocCreateCommand())
	cmd.AddCommand(newAllocListCommand())
	cmd.AddCommand(newAllocGetCommand())
	cmd.AddCommand(newAllocUsageCommand())
	cmd.AddCommand(newAllocReleaseCommand())
	cmd.AddCommand(newAllocApproveCommand())
	cmd.AddCommand(newAllocSettleCommand())
	cmd.AddCommand(newAllocDisputeCommand())

	return cmd
}

// allocClientCtx holds the resolved client + namespace for alloc subcommands.
type allocClientCtx struct {
	client   cli.ClientInterface
	activeNS string
}

func loadAllocCtx() (*allocClientCtx, error) {
	config, err := cli.LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	ctx, err := config.GetCurrentContext()
	if err != nil {
		return nil, err
	}
	activeNS := resolveActiveNamespace(ctx)
	if allocNamespace != "" {
		activeNS = allocNamespace
	}
	return &allocClientCtx{
		client:   ClientFactory(ctx.Server, ctx.AccessToken),
		activeNS: activeNS,
	}, nil
}

// ---------- alloc create ----------

func newAllocCreateCommand() *cobra.Command {
	var (
		resourceRef string
		amount      float64
		unit        string
		duration    string
		consumer    string
		purpose     string
	)

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a resource allocation",
		Example: `  one alloc create --resource bms/gpu-farm-01 --amount 4 --unit A100-hour --duration 2h
  one alloc create --resource bms/gpu-farm-01 --amount 4 --unit A100-hour --consumer alice --purpose "LLM training"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ac, err := loadAllocCtx()
			if err != nil {
				return err
			}

			// Parse resource ref: "kind/name" or "kind/name@namespace"
			refKind, refName, refNS, err := parseResourceRef(resourceRef)
			if err != nil {
				return err
			}
			if refNS == "" {
				refNS = ac.activeNS
			}

			// Fetch the resource to copy pricing info.
			resType, err := resolveResource(refKind)
			if err != nil {
				return err
			}
			// Resolve to PascalCase Kind for the allocation body.
			resolvedKind, ok := models.ResourceToKind(resType)
			if !ok {
				resolvedKind = refKind // fallback
			}
			refResource, err := ac.client.GetResource(resType, refName, refNS)
			if err != nil {
				return fmt.Errorf("failed to fetch resource %s/%s: %w", refKind, refName, err)
			}

			// Extract pricing from resource spec.
			spec, _ := refResource["spec"].(map[string]interface{})
			pricing, _ := spec["pricing"].(map[string]interface{})
			if pricing == nil {
				return fmt.Errorf("resource %s/%s has no pricing info", refKind, refName)
			}

			// Build lease.
			now := time.Now().UTC()
			lease := map[string]interface{}{
				"start": now.Format(time.RFC3339),
			}
			if duration != "" {
				d, err := time.ParseDuration(duration)
				if err != nil {
					return fmt.Errorf("invalid duration: %w", err)
				}
				lease["end"] = now.Add(d).Format(time.RFC3339)
			}

			// Determine unit from flag or pricing.
			if unit == "" {
				unit, _ = pricing["unit"].(string)
			}
			if unit == "" {
				return fmt.Errorf("--unit is required (resource has no pricing.unit)")
			}

			// Generate name.
			allocName := fmt.Sprintf("alloc-%d", now.UnixMilli()%1000000)

			// Build allocation body.
			body := map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Allocation",
				"metadata": map[string]interface{}{
					"name":      allocName,
					"namespace": ac.activeNS,
					"labels": map[string]interface{}{
						"respool.resource-kind": resolvedKind,
						"respool.resource-name": refName,
						"respool.consumer":      consumer,
					},
				},
				"spec": map[string]interface{}{
					"resource_ref": map[string]interface{}{
						"kind":      resolvedKind,
						"name":      refName,
						"namespace": refNS,
					},
					"amount": map[string]interface{}{
						"value": amount,
						"unit":  unit,
					},
					"lease":   lease,
					"pricing": pricing,
					"purpose": purpose,
				},
			}

			result, err := ac.client.CreateResource("allocations", body, ac.activeNS)
			if err != nil {
				return fmt.Errorf("failed to create allocation: %w", err)
			}

			out, _ := json.MarshalIndent(result, "", "  ")
			fmt.Printf("✓ Created Allocation/%s\n%s\n", allocName, string(out))
			return nil
		},
	}

	cmd.Flags().StringVar(&resourceRef, "resource", "", "Resource reference (e.g. bms/gpu-farm-01)")
	cmd.Flags().Float64Var(&amount, "amount", 0, "Amount to allocate")
	cmd.Flags().StringVar(&unit, "unit", "", "Unit (e.g. A100-hour, vCPU-hour)")
	cmd.Flags().StringVar(&duration, "duration", "", "Lease duration (e.g. 2h, 30m)")
	cmd.Flags().StringVar(&consumer, "consumer", "", "Consumer identifier")
	cmd.Flags().StringVar(&purpose, "purpose", "", "Purpose description")
	_ = cmd.MarkFlagRequired("resource")
	_ = cmd.MarkFlagRequired("amount")

	return cmd
}

// ---------- alloc list ----------

func newAllocListCommand() *cobra.Command {
	var (
		phase    string
		consumer string
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List allocations",
		Example: `  one alloc list
  one alloc list --phase active
  one alloc list --consumer alice`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ac, err := loadAllocCtx()
			if err != nil {
				return err
			}

			// Build OneQL query.
			var parts []string
			if phase != "" {
				parts = append(parts, "label.respool.phase:"+phase)
			}
			if consumer != "" {
				parts = append(parts, "label.respool.consumer:"+consumer)
			}
			query := strings.Join(parts, " ")

			result, err := ac.client.SearchResources("allocations", query, 1, 100, ac.activeNS)
			if err != nil {
				return fmt.Errorf("failed to list allocations: %w", err)
			}

			out, _ := json.MarshalIndent(result, "", "  ")
			fmt.Println(string(out))
			return nil
		},
	}

	cmd.Flags().StringVar(&phase, "phase", "", "Filter by phase (pending|active|released|settled|disputed)")
	cmd.Flags().StringVar(&consumer, "consumer", "", "Filter by consumer")

	return cmd
}

// ---------- alloc get ----------

func newAllocGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Get allocation details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ac, err := loadAllocCtx()
			if err != nil {
				return err
			}

			result, err := ac.client.GetResource("allocations", args[0], ac.activeNS)
			if err != nil {
				return fmt.Errorf("failed to get allocation: %w", err)
			}

			out, _ := json.MarshalIndent(result, "", "  ")
			fmt.Println(string(out))
			return nil
		},
	}
}

// ---------- alloc usage ----------

func newAllocUsageCommand() *cobra.Command {
	var amount float64

	cmd := &cobra.Command{
		Use:   "usage <name>",
		Short: "Update usage for an allocation",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ac, err := loadAllocCtx()
			if err != nil {
				return err
			}

			existing, err := ac.client.GetResource("allocations", args[0], ac.activeNS)
			if err != nil {
				return fmt.Errorf("failed to get allocation: %w", err)
			}

			status, _ := existing["status"].(map[string]interface{})
			if status == nil {
				status = map[string]interface{}{}
			}
			status["usage_reported"] = amount
			existing["status"] = status

			_, err = ac.client.UpdateResource("allocations", args[0], existing, ac.activeNS)
			if err != nil {
				return fmt.Errorf("failed to update usage: %w", err)
			}

			fmt.Printf("✓ Updated usage for %s: %.2f\n", args[0], amount)
			return nil
		},
	}

	cmd.Flags().Float64Var(&amount, "amount", 0, "Usage amount")
	_ = cmd.MarkFlagRequired("amount")

	return cmd
}

// ---------- alloc release ----------

func newAllocReleaseCommand() *cobra.Command {
	var reason string

	cmd := &cobra.Command{
		Use:   "release <name>",
		Short: "Release an allocation",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return patchAllocPhase(args[0], "released", map[string]interface{}{
				"release_reason": reason,
			})
		},
	}

	cmd.Flags().StringVar(&reason, "reason", "completed", "Release reason (completed|cancelled|timeout|exhausted)")

	return cmd
}

// ---------- alloc approve ----------

func newAllocApproveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "approve <name>",
		Short: "Approve a pending allocation",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return patchAllocPhase(args[0], "active", nil)
		},
	}
}

// ---------- alloc settle ----------

func newAllocSettleCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "settle <name>",
		Short: "Mark allocation as settled",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return patchAllocPhase(args[0], "settled", nil)
		},
	}
}

// ---------- alloc dispute ----------

func newAllocDisputeCommand() *cobra.Command {
	var reason string

	cmd := &cobra.Command{
		Use:   "dispute <name>",
		Short: "Dispute a settled allocation",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return patchAllocPhase(args[0], "disputed", map[string]interface{}{
				"dispute_reason": reason,
			})
		},
	}

	cmd.Flags().StringVar(&reason, "reason", "", "Dispute reason")

	return cmd
}

// ---------- helpers ----------

func patchAllocPhase(name, newPhase string, extraStatus map[string]interface{}) error {
	ac, err := loadAllocCtx()
	if err != nil {
		return err
	}

	existing, err := ac.client.GetResource("allocations", name, ac.activeNS)
	if err != nil {
		return fmt.Errorf("failed to get allocation: %w", err)
	}

	status, _ := existing["status"].(map[string]interface{})
	if status == nil {
		status = map[string]interface{}{}
	}
	status["phase"] = newPhase
	for k, v := range extraStatus {
		status[k] = v
	}
	existing["status"] = status

	_, err = ac.client.UpdateResource("allocations", name, existing, ac.activeNS)
	if err != nil {
		return fmt.Errorf("failed to update allocation: %w", err)
	}

	fmt.Printf("✓ Allocation %s → %s\n", name, newPhase)
	return nil
}

// parseResourceRef parses "kind/name" or "kind/name@namespace".
func parseResourceRef(ref string) (kind, name, ns string, err error) {
	if ref == "" {
		return "", "", "", fmt.Errorf("resource reference is required")
	}

	if idx := strings.LastIndex(ref, "@"); idx > 0 {
		ns = ref[idx+1:]
		ref = ref[:idx]
	}

	parts := strings.SplitN(ref, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", fmt.Errorf("invalid resource reference: %q (expected kind/name)", ref)
	}

	return parts[0], parts[1], ns, nil
}
