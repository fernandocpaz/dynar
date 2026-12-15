package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/fernandocpaz/dynar/internal/logs"
)

// coverage belongs to a single scope. Never carry pending windows to a new
// cluster or namespace. Counts describe the latest foreground read, not a
// cumulative estimate based on overlapping polls.
type coverage struct {
	pending   []window
	rows      int
	expected  *int64
	checked   bool
	backfill  int
	uncertain bool
}

func (s coverage) summary() string {
	rows := fmt.Sprintf("%d read", s.rows)
	if s.expected != nil {
		rows = fmt.Sprintf("%d/%d Grail", s.rows, *s.expected)
		if missing := *s.expected - int64(s.rows); missing > 0 {
			rows += fmt.Sprintf(" (%d missing)", missing)
		}
	} else if s.checked {
		rows += " (count unknown)"
	}
	parts := []string{"Logs", rows}
	if len(s.pending) > 0 {
		parts = append(parts, fmt.Sprintf("%d pending", len(s.pending)))
	}
	if s.uncertain {
		parts = append(parts, "unverified")
	}
	if s.backfill > 0 {
		parts = append(parts, fmt.Sprintf("%d backfill rows", s.backfill))
	}
	return strings.Join(parts, " · ")
}

// Combine adjacent or overlapping windows. The caller owns the input slice.
func mergeWindows(windows []window) []window {
	sort.Slice(windows, func(i, j int) bool { return windows[i].from.Before(windows[j].from) })
	out := windows[:0]
	for _, w := range windows {
		if !w.to.After(w.from) {
			continue
		}
		if len(out) == 0 || out[len(out)-1].to.Before(w.from) {
			out = append(out, w)
		} else if w.to.After(out[len(out)-1].to) {
			out[len(out)-1].to = w.to
		}
	}
	// Bound metadata even in a session with many disjoint failures.
	// Widen the oldest task instead of forgetting unresolved work.
	const maxPending = 256
	if len(out) > maxPending {
		start := out[0].from
		out = out[len(out)-maxPending:]
		out[0].from = start
	}
	return out
}

// update is shared by the interactive broker and text/NDJSON followers.
// Read the live interval first. If it overlaps a pending interval, only retry
// the older prefix separately. Both operations share a single hard budget.
func (c Collector) update(ctx context.Context, source, ns, cluster string, w window, prev coverage) ([]logs.Event, coverage, []string, error) {
	var older []window
	for _, gap := range prev.pending {
		if gap.to.After(w.from) {
			gap.to = w.from
		}
		if gap.from.Before(gap.to) {
			older = append(older, gap)
		}
	}
	live := c
	if len(older) > 0 && c.MaxQueries > 1 {
		// Keep making progress even if the five-minute overlap stays busy.
		live.MaxQueries -= max(1, c.MaxQueries/4)
	}
	current, err := live.read(ctx, source, ns, cluster, w)
	if err != nil {
		return nil, prev, nil, err
	}
	state := coverage{
		rows: len(current.events), expected: current.expected, checked: c.Count != nil,
		uncertain: prev.uncertain || len(current.warnings) > 0,
	}
	remaining := c.MaxQueries - current.calls
	for i, gap := range older {
		if remaining == 0 {
			current.pending = append(current.pending, older[i:]...)
			break
		}
		retry := c
		retry.MaxQueries = remaining
		part, err := retry.read(ctx, source, ns, cluster, gap)
		if err != nil {
			if ctx.Err() != nil {
				return nil, prev, nil, ctx.Err()
			}
			// A failed historical request must not discard live data or
			// move the recovery cursor past any unprocessed interval.
			current.pending = append(current.pending, older[i:]...)
			current.warnings = append(current.warnings, "backfill failed, will retry "+gap.String())
			break
		}
		remaining -= part.calls
		state.backfill += len(part.events)
		state.uncertain = state.uncertain || len(part.warnings) > 0
		current.events = append(current.events, part.events...)
		if part.comparison != "" {
			current.warnings = append(current.warnings, part.comparison)
		}
		current.warnings = append(current.warnings, part.warnings...)
		current.pending = append(current.pending, part.pending...)
	}
	current.pending = mergeWindows(current.pending)
	state.pending = current.pending
	return current.events, state, current.notices(), nil
}

// Live coverage and the bounded display are separate. A successful fetch
// cannot put evicted history back in the picker.
func (b *Broker) coverageLine() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	line := b.coverage.summary()
	if b.lastError != nil {
		line += " · poll failed"
	}
	if b.overflow > 0 {
		line += fmt.Sprintf(" · %d missed live", b.overflow)
	}
	if b.evicted > 0 {
		line += fmt.Sprintf(" · %d evicted", b.evicted)
	}
	return line
}
