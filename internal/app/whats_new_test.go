package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestWhatsNewCommandUsesBundledVersion(t *testing.T) {
	old := Version
	Version = "v0.4.27"
	t.Cleanup(func() { Version = old })
	t.Setenv("DYNAR_CONFIG", filepath.Join(t.TempDir(), "nonexistent", "config.json"))
	var output, errout bytes.Buffer
	if code := Run(context.Background(), []string{"whats-new"}, &output, &errout); code != 0 ||
		!strings.Contains(output.String(), "What's New in v0.4.27") ||
		!strings.Contains(output.String(), "--from") || errout.Len() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, &output, &errout)
	}
}

func TestWhatsNewViewHandlesResizeAndDismissal(t *testing.T) {
	model := whatsNewView{version: "v1.0.0", notes: []string{"Test notes"}}
	sized, _ := model.Update(tea.WindowSizeMsg{Width: 42, Height: 20})
	model = sized.(whatsNewView)
	if !strings.Contains(model.View(), "Test notes") || !strings.Contains(model.View(), "Enter/Esc") {
		t.Fatal(model.View())
	}
	after, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !after.(whatsNewView).seen || after.(whatsNewView).quit {
		t.Fatal("Enter did not acknowledge and continue")
	}
	after, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if after.(whatsNewView).seen || !after.(whatsNewView).quit {
		t.Fatal("Ctrl+C did not exit without acknowledging")
	}
}

func TestPreviouslySeenReleaseDoesNotOpenPrompt(t *testing.T) {
	old := Version
	Version = "v0.4.27"
	t.Cleanup(func() { Version = old })
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path+".whats-new-"+Version, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if quit, err := showWhatsNewOnce(context.Background(), path, &buf); err != nil || quit || buf.Len() != 0 {
		t.Fatalf("already acknowledged notes ran again: quit=%v err=%v", quit, err)
	}
}
