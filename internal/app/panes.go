package app

import (
	"fmt"
	"golang.org/x/term"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
)

// SplitPaneArgs launches one exact workload per pane.
func SplitPaneArgs(workloads []string, opts SharedOptions, executable string) []string {
	return splitPaneArgs(workloads, opts, executable, false)
}

// SplitPodPaneArgs launches one Grail pod per pane. It must not use the
// workload filter, which could include multiple replicas.
func SplitPodPaneArgs(pods []string, opts SharedOptions, executable string) []string {
	return splitPaneArgs(pods, opts, executable, true)
}

func splitPaneArgs(names []string, opts SharedOptions, executable string, podMode bool) []string {
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 || height <= 0 {
		width, height = 120, 36
	}
	return paneArgsForSize(names, opts, executable, podMode, width, height)
}

// Favor enough columns to read a log line and enough rows to follow its context.
func paneColumns(count, width, height int) int {
	best, score := 1, 0.0
	for columns := 1; columns <= count; columns++ {
		rows := (count + columns - 1) / columns
		fit := math.Min(float64(width-columns+1)/float64(columns)/80,
			float64(height-rows+1)/float64(rows)/16)
		if fit > score {
			best, score = columns, fit
		}
	}
	return best
}

func paneArgsForSize(names []string, opts SharedOptions, executable string, podMode bool, width, height int) []string {
	if len(names) == 0 {
		return nil
	}
	child := func(name string) []string {
		args := []string{executable, "-n", opts.Namespace}
		if podMode {
			args = append(args, "--pod-exact", name)
		} else {
			args = append(args, "--service", name, "--service-exact")
		}
		args = append(args, "--no-update-check")
		if opts.Source != "" && opts.Source != "default" {
			args = append(args, "--source", opts.Source)
		}
		if opts.Cluster != "" {
			args = append(args, "--cluster", opts.Cluster)
		}
		if opts.Since > 0 {
			args = append(args, "--since", opts.Since.String())
		}
		if opts.Refresh > 0 {
			args = append(args, "--refresh", opts.Refresh.String())
		}
		if opts.BufferLines > 0 {
			args = append(args, "--buffer-lines", strconv.Itoa(opts.BufferLines))
		}
		if opts.Limit > 0 {
			args = append(args, "--limit", strconv.Itoa(opts.Limit))
		}
		if opts.MaxQueries > 0 {
			args = append(args, "--max-queries", strconv.Itoa(opts.MaxQueries))
		}
		if opts.VerifyCounts {
			args = append(args, "--verify-counts")
		}
		if opts.Search != "" {
			args = append(args, "--search", opts.Search)
		}
		if opts.FilterFile != "" {
			args = append(args, "--filter-file", opts.FilterFile)
		}
		if opts.Regex {
			args = append(args, "--regex")
		}
		if opts.Level != "" {
			args = append(args, "--level", opts.Level)
		}
		return args
	}
	args := []string{"-w", "0", "new-tab", "--title", "DynaR " + names[0], "--"}
	args = append(args, child(names[0])...)
	split := func(direction, name string, remaining int) {
		fraction := float64(remaining-1) / float64(remaining)
		args = append(args, ";", "split-pane", direction, "--size", strconv.FormatFloat(fraction, 'f', 6, 64), "--title", "DynaR "+name, "--")
		args = append(args, child(name)...)
	}
	columns := paneColumns(len(names), width, height)
	rows := (len(names) + columns - 1) / columns
	index := 0
	for row := 0; row < rows; row++ {
		// Spread spare panes across rows so the final row does not get squeezed.
		rowCount := len(names) / rows
		if row < len(names)%rows {
			rowCount++
		}
		if row+1 < rows {
			split("-H", names[index+rowCount], rows-row)
			if rowCount > 1 {
				args = append(args, ";", "move-focus", "up")
			}
		}
		for col := 1; col < rowCount; col++ {
			split("-V", names[index+col], rowCount-col+1)
		}
		if rowCount > 1 && row+1 < rows {
			args = append(args, ";", "move-focus", "down")
		}
		index += rowCount
	}
	return args
}

func LaunchSplitPanes(workloads []string, opts SharedOptions) error {
	return launchSplitPanes(workloads, opts, false)
}
func LaunchPodSplitPanes(pods []string, opts SharedOptions) error {
	return launchSplitPanes(pods, opts, true)
}
func launchSplitPanes(names []string, opts SharedOptions, podMode bool) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("DynaR split panes require Windows Terminal on Windows")
	}
	if len(names) == 0 {
		return fmt.Errorf("no workloads or pods selected for split panes")
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve DynaR executable: %w", err)
	}
	if _, err := exec.LookPath("wt"); err != nil {
		return fmt.Errorf("Windows Terminal wt.exe is not available in PATH: %w", err)
	}
	args := splitPaneArgs(names, opts, executable, podMode)
	if err := exec.Command("wt", args...).Start(); err != nil {
		return fmt.Errorf("launch Windows Terminal panes: %w", err)
	}
	return nil
}
