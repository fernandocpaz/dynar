package releasenotes

import (
	"reflect"
	"strings"
	"testing"
)

func TestReleaseSectionIsScopedAndTerminalSafe(t *testing.T) {
	input := "# Header\r\n## What's New\r\n\r\n- \x1b[31mSafe\x1b[0m\u009b\u202e note\r\n## Installation\r\n- Not a change"
	if notes := Extract(input, "What's New"); !reflect.DeepEqual(notes, []string{"Safe note"}) {
		t.Fatalf("wrong notes: %q", notes)
	}
	if notes := Extract(input, "v99.9.9"); len(notes) != 0 {
		t.Fatalf("nonmatching version returned notes: %q", notes)
	}
	input = "## v1.0.0\n" + strings.Repeat("- "+strings.Repeat("é", 500)+"\n", 20)
	if notes := Extract(input, "v1.0.0"); len(notes) != 8 || len([]rune(notes[0])) != 240 {
		t.Fatalf("release notes exceeded display limits")
	}
}
