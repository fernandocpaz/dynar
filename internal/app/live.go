package app

import (
	"context"
	"slices"
	"time"

	"github.com/fernandocpaz/dynar/internal/logs"
	"github.com/fernandocpaz/tailg/pkg/logui"
)

// One writer per broker. Never keep the broker lock across network calls.
func (b *Broker) refreshAt(ctx context.Context, end time.Time) error {
	b.mu.RLock()
	previous, state, start := b.lastEnd, b.coverage, b.cacheStart
	b.mu.RUnlock()
	from := previous.Add(-ingestionOverlap)
	if previous.IsZero() {
		from = end.Add(-b.history)
	} else if from.Before(start) {
		from = start
	}
	events, next, warnings, err := b.collector.update(ctx, b.source, b.namespace, b.cluster, window{from, end}, state)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastError = err
	if err != nil {
		return err
	}
	if previous.IsZero() {
		b.cacheStart = from
	}
	b.coverage = next
	b.warnings = warnings
	b.lastEnd = end
	before := len(b.store.Items)
	fresh := b.store.Add(events)
	b.evicted += int64(before + len(fresh) - len(b.store.Items))
	b.cacheComplete = b.evicted == 0 && len(next.pending) == 0 && !next.uncertain && len(warnings) == 0
	b.publish(fresh)
	return nil
}

// The viewer skips reconciliation when its inventory callback returns an error.
// Deliver changed sources first, including pods discovered during recovery.
// Report incomplete reads on stable inventories without freezing discovery.
func (b *Broker) viewerInventory(previous []logui.Source, selected, pods map[string]bool) func(context.Context) ([]logui.Source, error) {
	return func(context.Context) ([]logui.Source, error) {
		next := filterInventoryPods(b.Inventory(selected), pods)
		if slices.Equal(previous, next) {
			if err := b.Status(); err != nil {
				return nil, err
			}
		}
		previous = next
		return next, nil
	}
}

// publish runs under the broker lock. Queue whole immutable batches so a single
// busy refresh cannot overflow an 8,192-event channel during history replay.
// Limit queued polls to keep a stalled viewer from blocking other subscribers.
func (b *Broker) publish(fresh []logs.Event) {
	if len(b.subs) == 0 {
		return
	}
	batches := make(map[string][]logs.Event, len(b.subs))
	for _, e := range fresh {
		key := recordSource(e).Key()
		if len(b.subs[key]) > 0 {
			batches[key] = append(batches[key], e)
		}
	}
	for key, events := range batches {
		for ch := range b.subs[key] {
			select {
			case ch <- events:
			default:
				b.overflow += int64(len(events))
			}
		}
	}
}
