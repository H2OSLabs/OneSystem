package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ClientInterface defines the methods needed by the TUI
type ClientInterface interface {
	ListResources(kind string, page, size int, namespace string) (map[string]interface{}, error)
}

// Styles
var (
	titleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(lipgloss.Color("#7D56F4")).
			Padding(0, 1)

	itemStyle = lipgloss.NewStyle().
			PaddingLeft(2)

	selectedItemStyle = lipgloss.NewStyle().
				PaddingLeft(2).
				Foreground(lipgloss.Color("205"))

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))
)

type Machine struct {
	Name   string
	Status string
	IP     string
	Labels map[string]string
}

type Model struct {
	client   ClientInterface
	machines []Machine
	cursor   int
	quitting bool
	err      error
}

func NewModel(client ClientInterface) Model {
	return Model{
		client:   client,
		machines: []Machine{}, // Start empty, fetch in Init
		cursor:   0,
	}
}

type machinesMsg []Machine
type errMsg error

func (m Model) Init() tea.Cmd {
	return m.fetchMachines
}

func (m Model) fetchMachines() tea.Msg {
	if m.client == nil {
		return nil
	}

	// Fetch Machines
	resp, err := m.client.ListResources("Machine", 1, 100, "")
	if err != nil {
		return errMsg(err)
	}

	// Parse items
	var machines []Machine
	items, ok := resp["items"].([]interface{})
	if !ok {
		return errMsg(fmt.Errorf("invalid response format"))
	}

	for _, item := range items {
		mapItem, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		mac := Machine{
			Labels: make(map[string]string),
		}

		// Extract Metadata
		if meta, ok := mapItem["metadata"].(map[string]interface{}); ok {
			if name, ok := meta["name"].(string); ok {
				mac.Name = name
			}
			if labels, ok := meta["labels"].(map[string]interface{}); ok {
				for k, v := range labels {
					if s, ok := v.(string); ok {
						mac.Labels[k] = s
					}
				}
			}
		}

		// Extract Status
		if status, ok := mapItem["status"].(map[string]interface{}); ok {
			if s, ok := status["phase"].(string); ok {
				mac.Status = s
			}
			if ips, ok := status["addresses"].([]interface{}); ok && len(ips) > 0 {
				if ip, ok := ips[0].(string); ok {
					mac.IP = ip
				}
			}
		}

		machines = append(machines, mac)
	}
	return machinesMsg(machines)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.quitting = true
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}

		case "down", "j":
			if m.cursor < len(m.machines)-1 {
				m.cursor++
			}

		case "enter":
			// Select action (SSH)
			// For MVP, just print selection and quit
			return m, tea.Quit
		}

	case machinesMsg:
		m.machines = msg

	case errMsg:
		m.err = msg
	}
	return m, nil
}

func (m Model) View() string {
	if m.quitting {
		return "Bye!\n"
	}
	if m.err != nil {
		return fmt.Sprintf("Error: %v\nPress q to quit.", m.err)
	}

	s := titleStyle.Render("OneSystem TUI") + "\n\n"

	if len(m.machines) == 0 {
		s += "No machines found or loading...\n"
	}

	for i, machine := range m.machines {
		cursor := " "
		style := itemStyle
		if m.cursor == i {
			cursor = ">"
			style = selectedItemStyle
		}

		labelStr := ""
		for k, v := range machine.Labels {
			labelStr += fmt.Sprintf(" %s=%s", k, v)
		}

		line := fmt.Sprintf("%s %s (%s) - %s [%s]", cursor, machine.Name, machine.IP, machine.Status, strings.TrimSpace(labelStr))
		s += style.Render(line) + "\n"
	}

	s += "\n" + helpStyle.Render("j/k: navigate • q: quit") + "\n"

	return s
}
