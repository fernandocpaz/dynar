// Package releasenotes contains the user-facing release history shipped in DynaR.
package releasenotes

import (
	_ "embed"
	"strings"
	"unicode"

	"github.com/fernandocpaz/dynar/internal/logs"
)

//go:embed changes.md
var history string

// Extract returns a short, terminal-safe bullet list from one exact heading.
// Notes are descriptive only and cannot affect the installer or update target.
func Extract(markdown, heading string) []string {
	var notes []string
	inSection := false
	for _, line := range strings.Split(markdown, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			if inSection {
				break
			}
			inSection = line == "## "+heading
			continue
		}
		if !inSection || !strings.HasPrefix(line, "- ") {
			continue
		}
		note := strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, logs.SafeText(strings.TrimPrefix(line, "- "))))
		if note == "" {
			continue
		}
		if runes := []rune(note); len(runes) > 240 {
			note = string(runes[:239]) + "…"
		}
		notes = append(notes, note)
		if len(notes) == 8 {
			break
		}
	}
	return notes
}

func ForVersion(version string) []string { return Extract(history, version) }
