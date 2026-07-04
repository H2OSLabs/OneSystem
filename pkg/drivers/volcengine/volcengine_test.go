package volcengine

import (
	"testing"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/stretchr/testify/assert"
)

func TestVolcengineProvider_ImplementsInterface(t *testing.T) {
	var _ drivers.Provider = (*VolcengineProvider)(nil)

	provider, err := NewVolcengineProvider("fake-ak", "fake-sk", "cn-beijing")

	// Volcengine keys are not validated on creation either usually.
	if err == nil && provider != nil {
		assert.Equal(t, "volcengine", provider.Name())
	}
	assert.Implements(t, (*drivers.Provider)(nil), new(VolcengineProvider))
}
