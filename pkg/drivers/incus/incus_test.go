package incus

import (
	"testing"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/stretchr/testify/assert"
)

func TestIncusProvider_ImplementsInterface(t *testing.T) {
	var _ drivers.Provider = (*IncusProvider)(nil)

	// Test NewIncusProvider with Unix socket (no certs needed for logic check)
	provider, err := NewIncusProvider("", "", "")

	if err == nil && provider != nil {
		assert.Equal(t, "incus", provider.Name())
	}
	assert.Implements(t, (*drivers.Provider)(nil), new(IncusProvider))
}
