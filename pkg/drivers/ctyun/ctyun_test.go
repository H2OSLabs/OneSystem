package ctyun

import (
	"testing"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/stretchr/testify/assert"
)

func TestCtyunProvider_ImplementsInterface(t *testing.T) {
	var _ drivers.Provider = (*CtyunProvider)(nil)

	provider, err := NewCtyunProvider("fake", "fake", "cn-beijing")

	if err == nil && provider != nil {
		assert.Equal(t, "ctyun", provider.Name())
	}
	assert.Implements(t, (*drivers.Provider)(nil), new(CtyunProvider))
}
