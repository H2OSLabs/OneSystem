package models

import (
	"strings"
	"testing"
)

// TestNewKindsRegistered verifies that the 5 universal-resource Kinds are present.
func TestNewKindsRegistered(t *testing.T) {
	newKinds := []struct {
		kind     string
		resource string
		aliases  []string
	}{
		{"Document", "documents", []string{"doc"}},
		{"Image", "images", []string{"img"}},
		{"Dataset", "datasets", []string{"ds"}},
		{"Artifact", "artifacts", []string{"art"}},
		{"License", "licenses", []string{"lic"}},
	}

	for _, k := range newKinds {
		t.Run(k.kind, func(t *testing.T) {
			if !IsValidKind(k.kind) {
				t.Fatalf("IsValidKind(%q) = false", k.kind)
			}
			res, ok := KindToResource(k.kind)
			if !ok || res != k.resource {
				t.Fatalf("KindToResource(%q) = (%q, %v), want (%q, true)", k.kind, res, ok, k.resource)
			}
			kind, ok := ResourceToKind(k.resource)
			if !ok || kind != k.kind {
				t.Fatalf("ResourceToKind(%q) = (%q, %v), want (%q, true)", k.resource, kind, ok, k.kind)
			}
			for _, alias := range k.aliases {
				resolved, ok := ResolveAlias(alias)
				if !ok || resolved != k.resource {
					t.Errorf("ResolveAlias(%q) = (%q, %v), want (%q, true)", alias, resolved, ok, k.resource)
				}
			}
		})
	}
}

// TestKindCaseSensitivity verifies that IsValidKind is case-sensitive.
func TestKindCaseSensitivity(t *testing.T) {
	cases := []struct {
		input string
		want  bool
	}{
		{"Document", true},
		{"document", false},
		{"DOCUMENT", false},
		{"Image", true},
		{"image", false},
	}
	for _, c := range cases {
		if got := IsValidKind(c.input); got != c.want {
			t.Errorf("IsValidKind(%q) = %v, want %v", c.input, got, c.want)
		}
	}
}

// TestResolveAliasLowercaseKind verifies that lowercase Kind names resolve correctly.
func TestResolveAliasLowercaseKind(t *testing.T) {
	kinds := []struct {
		kind     string
		resource string
	}{
		{"Document", "documents"},
		{"Image", "images"},
		{"Dataset", "datasets"},
		{"Artifact", "artifacts"},
		{"License", "licenses"},
	}
	for _, k := range kinds {
		res, ok := ResolveAlias(strings.ToLower(k.kind))
		if !ok || res != k.resource {
			t.Errorf("ResolveAlias(%q) = (%q, %v), want (%q, true)", strings.ToLower(k.kind), res, ok, k.resource)
		}
	}
}

// TestNoAliasCollisions verifies that no two different Kinds share the same alias.
func TestNoAliasCollisions(t *testing.T) {
	seen := make(map[string]string) // alias → owning Kind
	for _, info := range AllKinds() {
		// Collect all names this Kind occupies
		names := []string{info.Resource, strings.ToLower(info.Kind)}
		names = append(names, info.Aliases...)

		for _, name := range names {
			if prev, exists := seen[name]; exists && prev != info.Kind {
				t.Errorf("alias %q is claimed by both %q and %q", name, prev, info.Kind)
			}
			seen[name] = info.Kind
		}
	}
}

// TestAllKindsRoundTrip verifies KindToResource and ResourceToKind for every registered Kind.
func TestAllKindsRoundTrip(t *testing.T) {
	for _, info := range AllKinds() {
		res, ok := KindToResource(info.Kind)
		if !ok {
			t.Errorf("KindToResource(%q) not found", info.Kind)
			continue
		}
		kind, ok := ResourceToKind(res)
		if !ok || kind != info.Kind {
			t.Errorf("round-trip failed: %q → %q → %q", info.Kind, res, kind)
		}
	}
}
