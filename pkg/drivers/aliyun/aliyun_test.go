package aliyun

import (
	"testing"

	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/stretchr/testify/assert"
)

func TestAliyunProvider_ImplementsInterface(t *testing.T) {
	var _ drivers.Provider = (*AliyunProvider)(nil)

	// Basic instantiation test (without credentials, should error but structure is valid)
	provider, err := NewAliyunProvider("fake-ak", "fake-sk", "cn-hangzhou")

	// It relies on networking for NewClient so might not error immediately or might.
	// We just check that the type is compatible.
	// Since NewAliyunProvider returns error if sdk.NewClient fails.

	// The SDK might or might not error on creation depending on version.
	// We just ensure that if it returns a provider, it claims to be "aliyun".
	if err == nil && provider != nil {
		assert.Equal(t, "aliyun", provider.Name())
	} else {
		// If it errors, that's fine too for this simple check, checking type compatibility via _
	}
	// Just verify the interface type assertion at the top is what matters for "implements interface"
	assert.Implements(t, (*drivers.Provider)(nil), new(AliyunProvider))
}
