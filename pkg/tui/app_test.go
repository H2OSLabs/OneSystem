package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type MockClient struct {
	mock.Mock
}

func (m *MockClient) ListResources(kind string, page, size int, namespace string) (map[string]interface{}, error) {
	args := m.Called(kind, page, size, namespace)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func TestNewModel(t *testing.T) {
	client := new(MockClient)
	m := NewModel(client)
	assert.Equal(t, 0, m.cursor)
	assert.False(t, m.quitting)
	assert.Empty(t, m.machines) // Starts empty now
}

func TestModel_Update_Quit(t *testing.T) {
	client := new(MockClient)
	m := NewModel(client)

	// Simulate pressing 'q'
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	newModel, cmd := m.Update(msg)

	finalModel := newModel.(Model)
	assert.True(t, finalModel.quitting)
	assert.NotNil(t, cmd)

	// Check if cmd is Quit. Hard to equal exact function, but we verify state.
}

func TestModel_Update_Navigation(t *testing.T) {
	client := new(MockClient)
	m := NewModel(client)
	// Inject dummy data
	m.machines = []Machine{{Name: "a"}, {Name: "b"}}

	// Press down 'j'
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	newModel, _ := m.Update(msg)
	assert.Equal(t, 1, newModel.(Model).cursor)

	// Press up 'k'
	msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}
	newModel, _ = newModel.Update(msg)
	assert.Equal(t, 0, newModel.(Model).cursor)
}

func TestModel_Init_Fetch(t *testing.T) {
	client := new(MockClient)
	m := NewModel(client)

	// Mock response
	mockResp := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"metadata": map[string]interface{}{
					"name": "test-machine",
				},
				"status": map[string]interface{}{
					"phase": "Running",
				},
			},
		},
	}
	client.On("ListResources", "Machine", 1, 100, "").Return(mockResp, nil)

	// Init should return fetch cmd
	cmd := m.Init()
	assert.NotNil(t, cmd)

	// Run the command (simulate)
	msg := cmd()

	// Check if msg is machinesMsg
	machines, ok := msg.(machinesMsg)
	assert.True(t, ok)
	assert.Len(t, machines, 1)
	assert.Equal(t, "test-machine", machines[0].Name)
}
