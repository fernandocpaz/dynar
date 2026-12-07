package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/fernandocpaz/dynar/internal/releasenotes"
)

func writeWhatsNew(w io.Writer, version string, notes []string) {
	fmt.Fprintf(w, "\nWhat's New in %s\n", version)
	for _, note := range notes {
		fmt.Fprintln(w, "  •", note)
	}
}

func whatsNewCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
			fmt.Fprintln(stdout, "Usage: dynar whats-new")
			return 0
		}
		fmt.Fprintln(stderr, "usage: dynar whats-new")
		return 2
	}
	version := InstalledVersion()
	notes := releasenotes.ForVersion(version)
	if len(notes) == 0 {
		fmt.Fprintln(stdout, "No bundled release notes for this build. See https://github.com/fernandocpaz/dynar/releases")
		return 0
	}
	writeWhatsNew(stdout, version, notes)
	return 0
}

type whatsNewView struct {
	version string
	notes   []string
	panel   viewport.Model
	ready   bool
	seen    bool
	quit    bool
}

func (m whatsNewView) Init() tea.Cmd { return nil }
func (m whatsNewView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		w, h := max(1, min(msg.Width-4, 94)), max(1, msg.Height-5)
		m.panel.Width, m.panel.Height = w, h
		m.panel.SetContent(lipgloss.NewStyle().Width(w).Render("• " + strings.Join(m.notes, "\n\n• ")))
		m.ready = true
	case tea.KeyMsg:
		switch msg.String() {
		case "enter", "esc":
			m.seen = true
			return m, tea.Quit
		case "ctrl+c":
			m.quit = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.panel, cmd = m.panel.Update(msg)
	return m, cmd
}
func (m whatsNewView) View() string {
	if !m.ready {
		return ""
	}
	return "What's New in DynaR " + m.version + "\n\n" +
		m.panel.View() + "\n\n↑/↓ Scroll  ·  Enter/Esc Continue"
}

// Interactive help is local, independent of the online update check and
// never written into redirected text/NDJSON output or split-pane children.
func showWhatsNewOnce(ctx context.Context, configPath string, out io.Writer) (bool, error) {
	if !StableBuild() {
		return false, nil
	}
	version := InstalledVersion()
	notes := releasenotes.ForVersion(version)
	if len(notes) == 0 {
		return false, nil
	}
	marker := configPath + ".whats-new-" + version
	if _, err := os.Stat(marker); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	result, err := tea.NewProgram(whatsNewView{version: version, notes: notes},
		tea.WithContext(ctx), tea.WithOutput(out), tea.WithAltScreen()).Run()
	if err != nil {
		return ctx.Err() != nil, err
	}
	view := result.(whatsNewView)
	if !view.seen {
		return view.quit, nil
	}
	return false, os.WriteFile(filepath.Clean(marker), nil, 0600)
}
