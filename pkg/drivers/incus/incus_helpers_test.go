package incus

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseIncusCPU(t *testing.T) {
	tests := []struct {
		name     string
		config   map[string]string
		expected int
	}{
		{"simple number", map[string]string{"limits.cpu": "4"}, 4},
		{"range", map[string]string{"limits.cpu": "0-3"}, 4},
		{"range 2-7", map[string]string{"limits.cpu": "2-7"}, 6},
		{"empty", map[string]string{}, 0},
		{"no key", map[string]string{"other": "value"}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, parseIncusCPU(tt.config))
		})
	}
}

func TestParseIncusMemoryMB(t *testing.T) {
	tests := []struct {
		name     string
		config   map[string]string
		expected int
	}{
		{"GiB", map[string]string{"limits.memory": "4GiB"}, 4096},
		{"GB", map[string]string{"limits.memory": "4GB"}, 4000},
		{"MiB", map[string]string{"limits.memory": "2048MiB"}, 2048},
		{"MB", map[string]string{"limits.memory": "2048MB"}, 2048},
		{"empty", map[string]string{}, 0},
		{"no key", map[string]string{"other": "value"}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, parseIncusMemoryMB(tt.config))
		})
	}
}
