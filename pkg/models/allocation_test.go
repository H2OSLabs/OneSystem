package models

import "testing"

func TestValidatePhaseTransition(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		to      string
		wantErr bool
	}{
		// Valid transitions
		{"pending→active", PhasePending, PhaseActive, false},
		{"active→released", PhaseActive, PhaseReleased, false},
		{"released→settled", PhaseReleased, PhaseSettled, false},
		{"settled→disputed", PhaseSettled, PhaseDisputed, false},
		{"disputed→settled", PhaseDisputed, PhaseSettled, false},

		// No-op (same phase)
		{"active→active", PhaseActive, PhaseActive, false},
		{"pending→pending", PhasePending, PhasePending, false},

		// Invalid transitions
		{"active→pending (backward)", PhaseActive, PhasePending, true},
		{"released→active (backward)", PhaseReleased, PhaseActive, true},
		{"pending→released (skip)", PhasePending, PhaseReleased, true},
		{"active→settled (skip)", PhaseActive, PhaseSettled, true},
		{"pending→disputed (skip)", PhasePending, PhaseDisputed, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePhaseTransition(tt.from, tt.to)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePhaseTransition(%q, %q) error = %v, wantErr %v", tt.from, tt.to, err, tt.wantErr)
			}
		})
	}
}

func TestIsValidPhase(t *testing.T) {
	for _, phase := range []string{PhasePending, PhaseActive, PhaseReleased, PhaseSettled, PhaseDisputed} {
		if !IsValidPhase(phase) {
			t.Errorf("IsValidPhase(%q) = false, want true", phase)
		}
	}
	if IsValidPhase("unknown") {
		t.Error("IsValidPhase(\"unknown\") = true, want false")
	}
}
