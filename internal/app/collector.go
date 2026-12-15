package app

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/fernandocpaz/dynar/internal/dynatrace"
	"github.com/fernandocpaz/dynar/internal/logs"
)

const (
	defaultLimit       = 5000
	defaultMaxQueries  = 32
	defaultBufferLines = 100000
	ingestionOverlap   = 5 * time.Minute
)

type QueryFunc func(context.Context, string, string, time.Time, time.Time, int) (dynatrace.Result, error)
type CountFunc func(context.Context, string, string, time.Time, time.Time) (int64, error)

type Collector struct {
	Query      QueryFunc
	Count      CountFunc
	Limit      int
	MaxQueries int
}

// A window is half-open. Pending windows are genuine work left for a later
// poll, separate from warnings such as sampling or an invalid timestamp.
type window struct{ from, to time.Time }

func (w window) String() string {
	return fmt.Sprintf("[%s, %s)", w.from.UTC().Format(time.RFC3339Nano), w.to.UTC().Format(time.RFC3339Nano))
}

type batch struct {
	events     []logs.Event
	pending    []window
	warnings   []string
	calls      int
	expected   *int64
	comparison string
}

func (r batch) notices() []string {
	var notes []string
	if r.comparison != "" {
		notes = append(notes, r.comparison)
	}
	if len(r.pending) > 0 {
		notes = append(notes, fmt.Sprintf("incomplete coverage in %d time range(s) including %s", len(r.pending), r.pending[0]))
	}
	return append(notes, r.warnings...)
}

func (c Collector) Load(ctx context.Context, source, namespace, cluster string, start, end time.Time) ([]logs.Event, []string, error) {
	r, err := c.read(ctx, source, namespace, cluster, window{start, end})
	return r.events, r.notices(), err
}

// read consumes the newest rows first, but returns chronological events to
// callers. Each accepted page covers a disjoint portion of the requested range.
func (c Collector) read(ctx context.Context, source, ns, cluster string, w window) (batch, error) {
	var r batch
	if c.Limit < 1 || c.MaxQueries < 1 || !w.to.After(w.from) {
		return r, fmt.Errorf("invalid collector limits or time range")
	}
	var scan func(window) error
	scan = func(part window) error {
		width := part.to.Sub(part.from)
		for part.to.After(part.from) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if r.calls >= c.MaxQueries {
				r.pending = append(r.pending, part)
				return nil
			}
			// Limit repeated scans of a large range using the observed time
			// spanned by the previous page. Expand again in quiet periods.
			from := part.to.Add(-width)
			if from.Before(part.from) {
				from = part.from
			}
			r.calls++
			result, err := c.Query(ctx, ns, cluster, from, part.to, c.Limit)
			if err != nil {
				return err
			}
			page, ordered, invalid := decodePage(result.Records, source, from, part.to)
			full := result.AtLimit || len(result.Records) >= c.Limit
			if full && ordered && len(result.Warnings) == 0 && len(page) > 0 && len(page) == len(result.Records) {
				oldest := page[len(page)-1].Timestamp
				cut := len(page) - 1
				for cut > 0 && page[cut-1].Timestamp.Equal(oldest) {
					cut--
				}
				if cut == 0 {
					// Time pagination alone cannot prove that an entire burst
					// at one timestamp fits. Keep it and continue with older rows.
					r.warnings = append(r.warnings, fmt.Sprintf("result limit reached at %s, logs sharing this timestamp may be missing (increase --limit)", oldest.Format(time.RFC3339Nano)))
					r.events = append(r.events, page...)
					part.to = oldest
					continue
				}
				// Re-read ALL rows at the boundary timestamp in the next page.
				// At budget exhaustion keep even the partial boundary for a
				// snapshot. The follow store de-duplicates the eventual replay.
				if r.calls == c.MaxQueries {
					cut = len(page)
				}
				r.events = append(r.events, page[:cut]...)
				width = 2 * part.to.Sub(oldest)
				part.to = oldest.Add(time.Nanosecond)
				continue
			}
			// A byte limit, an unordered page or a partial reply is not a
			// trustworthy cursor. Fall back to disjoint, newer-first halves.
			if full && part.to.Sub(from) > time.Nanosecond && r.calls+2 <= c.MaxQueries {
				mid := from.Add(part.to.Sub(from) / 2)
				if err := scan(window{mid, part.to}); err != nil {
					return err
				}
				part.to = mid
				width = mid.Sub(from)
				continue
			}
			if full && part.to.Sub(from) <= time.Nanosecond {
				r.warnings = append(r.warnings, fmt.Sprintf("indivisible result limit at %s", from.Format(time.RFC3339Nano)))
			} else if full {
				r.pending = append(r.pending, window{from, part.to})
			}
			if invalid > 0 {
				r.warnings = append(r.warnings, fmt.Sprintf("skipped %d records with invalid timestamps", invalid))
			}
			r.warnings = append(r.warnings, result.Warnings...)
			r.events = append(r.events, page...)
			part.to = from
			width = part.to.Sub(part.from)
		}
		return nil
	}
	if err := scan(w); err != nil {
		return r, err
	}
	sort.SliceStable(r.events, func(i, j int) bool { return r.events[i].Timestamp.Before(r.events[j].Timestamp) })
	r.verify(ctx, c, ns, cluster, w)
	return r, ctx.Err()
}

func decodePage(rows []map[string]any, source string, from, to time.Time) (page []logs.Event, ordered bool, invalid int) {
	page = make([]logs.Event, 0, len(rows))
	// Identical records within one response are separate occurrences.
	// Replayed pages assign the same occurrence numbers on later polls.
	occurrences := make(map[string]int, len(rows))
	ordered = true

	for _, row := range rows {
		e, err := logs.FromRecord(row, source)
		if err != nil {
			invalid++
			continue
		}
		if e.Timestamp.Before(from) || !e.Timestamp.Before(to) {
			continue
		}
		if len(page) > 0 && e.Timestamp.After(page[len(page)-1].Timestamp) {
			ordered = false
		}
		occurrences[e.Identity]++
		if n := occurrences[e.Identity]; n > 1 {
			e.Identity += "/" + strconv.Itoa(n)
		}
		page = append(page, e)
	}
	return page, ordered, invalid
}

// Spend only spare budget on verification. A count is a second read of
// Grail and can change during ingestion. Never use it to discard events.
func (r *batch) verify(ctx context.Context, c Collector, ns, cluster string, w window) {
	if c.Count == nil || r.calls >= c.MaxQueries || ctx.Err() != nil {
		return
	}
	r.calls++
	total, err := c.Count(ctx, ns, cluster, w.from, w.to)
	if err != nil {
		r.warnings = append(r.warnings, "Grail count unavailable")
		return
	}
	r.expected = &total
	if int64(len(r.events)) != total {
		r.comparison = fmt.Sprintf("Grail count mismatch, retrieved %d of %d records in %s", len(r.events), total, w)
		// A late arrival can be anywhere in this interval. Revisit the
		// uncovered part outside the normal overlap on a subsequent poll.
		if len(r.pending) == 0 && len(r.warnings) == 0 {
			r.pending = append(r.pending, w)
		}
	}
}
