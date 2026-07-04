package models

import "fmt"

// Allocation phase constants define the lifecycle states.
const (
	PhasePending  = "pending"
	PhaseActive   = "active"
	PhaseReleased = "released"
	PhaseSettled  = "settled"
	PhaseDisputed = "disputed"
)

// validPhaseTransitions defines the allowed state machine transitions.
// Key = current phase, Value = set of allowed next phases.
var validPhaseTransitions = map[string]map[string]bool{
	PhasePending:  {PhaseActive: true},
	PhaseActive:   {PhaseReleased: true},
	PhaseReleased: {PhaseSettled: true},
	PhaseSettled:  {PhaseDisputed: true},
	PhaseDisputed: {PhaseSettled: true},
}

// ValidatePhaseTransition checks whether transitioning from oldPhase to
// newPhase is allowed by the Allocation state machine.
func ValidatePhaseTransition(oldPhase, newPhase string) error {
	if oldPhase == newPhase {
		return nil // no-op
	}
	allowed, ok := validPhaseTransitions[oldPhase]
	if !ok {
		return fmt.Errorf("unknown current phase: %q", oldPhase)
	}
	if !allowed[newPhase] {
		return fmt.Errorf("invalid phase transition: %s → %s", oldPhase, newPhase)
	}
	return nil
}

// IsValidPhase returns true if the given phase is a known Allocation phase.
func IsValidPhase(phase string) bool {
	switch phase {
	case PhasePending, PhaseActive, PhaseReleased, PhaseSettled, PhaseDisputed:
		return true
	}
	return false
}
