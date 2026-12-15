package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fernandocpaz/dynar/internal/dynatrace"
	"github.com/fernandocpaz/dynar/internal/logs"
)

// Emulate Grail's descending timestamp order and server-side record cap.
// Generate only the requested rows so the volume test exercises real parsing,
// time pagination, identity tracking and eviction without a tenant.
func uniformLogs(start time.Time, step time.Duration, count int, calls *int) QueryFunc {
	return func(ctx context.Context, ns, cluster string, a, b time.Time, limit int) (dynatrace.Result, error) {
		*calls++
		last := min(count-1, int((b.Sub(start)-1)/step))
		var result dynatrace.Result
		for i := last; i >= 0 && len(result.Records) < limit; i-- {
			ts := start.Add(time.Duration(i) * step)
			if ts.Before(a) {
				break
			}
			result.Records = append(result.Records, map[string]any{
				"timestamp": ts.Format(time.RFC3339Nano), "content": fmt.Sprintf("log %d", i),
				"k8s.namespace.name": ns, "k8s.cluster.name": cluster, "k8s.workload.name": "shop",
				"loglevel": "INFO",
			})
		}
		result.AtLimit = len(result.Records) >= limit
		return result, ctx.Err()
	}
}

func TestSixtyThousandLogsWithinOriginalBudget(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const n = 60000
	for _, limit := range []int{2000, defaultLimit} {
		t.Run(fmt.Sprintf("limit-%d", limit), func(t *testing.T) {
			calls := 0
			c := Collector{Limit: limit, MaxQueries: defaultMaxQueries, Query: uniformLogs(start, 30*time.Millisecond, n, &calls)}
			b := NewBroker(c, "test", "demo-shop", "east", 30*time.Minute, time.Second, defaultBufferLines)
			end := start.Add(30 * time.Minute)
			if err := b.refreshAt(context.Background(), end); err != nil {
				t.Fatal(err)
			}
			t.Logf("%d retained after %d queries", len(b.store.Items), calls)
			if calls > 32 || len(b.store.Items) != n || !b.cacheComplete || b.Status() != nil {
				t.Fatalf("calls=%d, retained=%d, status=%v", calls, len(b.store.Items), b.Status())
			}
			for i, e := range b.store.Items {
				if !e.Timestamp.Equal(start.Add(time.Duration(i) * 30 * time.Millisecond)) {
					t.Fatalf("skipped or repeated timestamp at %d: %s", i, e.Timestamp)
				}
			}
			if err := b.refreshAt(context.Background(), end.Add(10*time.Second)); err != nil {
				t.Fatal(err)
			}
			if len(b.store.Items) != n || b.evicted != 0 {
				t.Fatalf("poll replayed rows, %d retained, %d evicted", len(b.store.Items), b.evicted)
			}
		})
	}
}

func TestOldGapSurvivesFailureAndRecoversAlongsideLiveLogs(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	calls := 0
	base := uniformLogs(start, time.Minute, 70, &calls)
	fail := false
	c := Collector{Limit: 10, MaxQueries: 3, Query: func(ctx context.Context, ns, cl string, a, b time.Time, limit int) (dynatrace.Result, error) {
		if fail && b.Before(end.Add(-ingestionOverlap)) {
			calls++
			return dynatrace.Result{}, errors.New("backfill unavailable")
		}
		return base(ctx, ns, cl, a, b, limit)
	}}
	b := NewBroker(c, "test", "demo-shop", "east", time.Hour, time.Minute, 100)
	if err := b.refreshAt(context.Background(), end); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || b.Status() == nil || b.cacheComplete || len(b.coverage.pending) != 1 ||
		b.store.Items[len(b.store.Items)-1].Message != "log 59" {
		t.Fatalf("newest logs or pending interval lost: calls=%d, status=%v", calls, b.Status())
	}
	original := b.coverage.pending[0]
	fail = true
	calls = 0
	if err := b.refreshAt(context.Background(), end.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if calls > 3 || b.Status() == nil || !strings.Contains(b.Status().Error(), "backfill failed") || len(b.coverage.pending) != 1 ||
		b.coverage.pending[0] != original || b.store.Items[len(b.store.Items)-1].Message != "log 60" {
		t.Fatalf("failed retry blocked live logs or dropped pending history: %+v %v", b.coverage, b.Status())
	}
	fail = false
	for i := 2; i <= 5; i++ {
		calls = 0
		if err := b.refreshAt(context.Background(), end.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if calls > 3 {
			t.Fatalf("exceeded budget: %d", calls)
		}
		if len(b.coverage.pending) > 0 && b.Status() == nil {
			t.Fatal("unresolved gap cleared too soon")
		}
	}
	if b.Status() != nil || !b.cacheComplete || len(b.store.Items) != 65 {
		t.Fatalf("failed recovery: %d retained, %v", len(b.store.Items), b.Status())
	}
	for i, row := range b.store.Items {
		if row.Message != fmt.Sprintf("log %d", i) {
			t.Fatalf("wrong row %d: %s", i, row.Message)
		}
	}
}

func TestPageBoundaryTiesAndUnpageableBurst(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name    string
		offsets []int
		want    int
		partial bool
	}{
		{"boundary", []int{6, 5, 4, 4, 4, 3, 2, 1, 0}, 9, false},
		{"single timestamp saturated", []int{6, 5, 4, 4, 4, 4, 4, 3, 2, 1, 0}, 10, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			c := Collector{Limit: 4, MaxQueries: 12, Query: func(ctx context.Context, _, _ string, from, to time.Time, limit int) (dynatrace.Result, error) {
				calls++
				var page dynatrace.Result
				for i, n := range test.offsets {
					ts := start.Add(time.Duration(n) * time.Nanosecond)
					if ts.Before(from) || !ts.Before(to) {
						continue
					}
					page.Records = append(page.Records, map[string]any{"timestamp": ts.Format(time.RFC3339Nano), "content": fmt.Sprint(i)})
					if len(page.Records) == limit {
						page.AtLimit = true
						break
					}
				}
				return page, nil
			}}
			rows, notes, err := c.Load(context.Background(), "test", "demo-shop", "", start, start.Add(time.Second))
			store := logs.NewStore(30)
			if err != nil || len(rows) != test.want || len(store.Add(rows)) != test.want || calls > 12 || (len(notes) > 0) != test.partial {
				t.Fatalf("got %d rows in %d calls, notes=%v err=%v", len(rows), calls, notes, err)
			}
			if !rows[0].Timestamp.Equal(start) || !rows[len(rows)-1].Timestamp.Equal(start.Add(6*time.Nanosecond)) {
				t.Fatal("missing old or new side of burst")
			}
		})
	}
}

func TestCountAndDisplayCapacityAreIndependent(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	c := Collector{Limit: 10, MaxQueries: 2, Query: uniformLogs(start, time.Second, 6, &calls)}
	c.Count = func(_ context.Context, ns, cl string, from, to time.Time) (int64, error) {
		calls++
		if ns != "demo-shop" || cl != "east" || !from.Equal(start) || !to.Equal(start.Add(time.Minute)) {
			t.Fatal("verification scope mismatch")
		}
		return 8, nil
	}
	b := NewBroker(c, "test", "demo-shop", "east", time.Minute, time.Second, 3)
	if err := b.refreshAt(context.Background(), start.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	line := b.coverageLine()
	if calls != 2 || !strings.Contains(line, "6/8 Grail") || !strings.Contains(line, "2 missing") || !strings.Contains(line, "3 evicted") || b.cacheComplete || b.Status() == nil {
		t.Fatalf("confused eviction and missing records: %s", line)
	}
	calls = 0
	c.MaxQueries = 1
	_, s, _, err := c.update(context.Background(), "test", "demo-shop", "east", window{start, start.Add(time.Minute)}, coverage{})
	if err != nil || calls != 1 || s.expected != nil || !strings.Contains(s.summary(), "count unknown") {
		t.Fatalf("unexpected count: %+v calls=%d err=%v", s, calls, err)
	}
}

func TestSplitPanesInheritLogBudget(t *testing.T) {
	opts := SharedOptions{Namespace: "demo-shop", Limit: 1234, MaxQueries: 7, VerifyCounts: true, BufferLines: 45678}
	for _, mode := range []bool{false, true} {
		args := strings.Join(paneArgsForSize([]string{"one", "two"}, opts, "dynar", mode, 200, 40), " ")
		for _, flag := range []string{"--limit 1234", "--max-queries 7", "--verify-counts", "--buffer-lines 45678"} {
			if strings.Count(args, flag) != 2 {
				t.Fatalf("missing %q in %q", flag, args)
			}
		}
	}
}

func TestDistinctOccurrencesSurviveReplayedResponses(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := Collector{Limit: 20, MaxQueries: 3, Query: func(ctx context.Context, ns, cluster string, from, to time.Time, limit int) (dynatrace.Result, error) {
		var r dynatrace.Result
		for _, msg := range []string{"repeated", "repeated", "different"} {
			r.Records = append(r.Records, map[string]any{"timestamp": start.Format(time.RFC3339Nano), "id": "reused", "content": msg})
		}
		return r, nil
	}}
	store := logs.NewStore(10)
	for i, want := range []int{3, 0} {
		events, _, err := c.Load(context.Background(), "test", "demo-shop", "", start, start.Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}
		if got := len(store.Add(events)); got != want {
			t.Fatalf("read %d yielded %d new rows, want %d", i, got, want)
		}
	}
}

func TestBurstDeliveredWhileSubscriberBusy(t *testing.T) {
	b := NewBroker(Collector{}, "test", "demo-shop", "", time.Minute, time.Second, 100)
	data := make([]logs.Event, 10000)
	for i := range data {
		data[i].Pod = "shop-1"
		data[i].Container = "app"
	}
	key := recordSource(data[0]).Key()
	ch := make(chan []logs.Event, 1)
	b.subs[key] = map[chan []logs.Event]struct{}{ch: {}}
	b.publish(data)
	if len(ch) != 1 || b.overflow != 0 {
		t.Fatal("first poll should fit regardless of burst size")
	}
	b.publish(data[:3])
	if b.overflow != 3 || len(<-ch) != len(data) {
		t.Fatal("backpressure lost events without reporting them")
	}
}

func TestCountMismatchRecoversLateArrivalOutsideOverlap(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	late := start.Add(2 * time.Minute)
	now := end.Add(-time.Minute)
	available := false
	calls := 0
	c := Collector{Limit: 20, MaxQueries: 4}
	c.Query = func(_ context.Context, _, _ string, a, b time.Time, limit int) (dynatrace.Result, error) {
		calls++
		var result dynatrace.Result
		for _, ts := range []time.Time{now, late} {
			if !ts.Before(a) && ts.Before(b) && (ts != late || available) {
				result.Records = append(result.Records, map[string]any{"timestamp": ts.Format(time.RFC3339Nano), "content": "payment"})
			}
		}
		return result, nil
	}
	c.Count = func(_ context.Context, _, _ string, a, b time.Time) (int64, error) {
		calls++
		available = true
		var n int64
		for _, ts := range []time.Time{now, late} {
			if !ts.Before(a) && ts.Before(b) {
				n++
			}
		}
		return n, nil
	}
	b := NewBroker(c, "test", "demo-shop", "east", 30*time.Minute, time.Second, 10)
	if err := b.refreshAt(context.Background(), end); err != nil {
		t.Fatal(err)
	}
	if len(b.coverage.pending) != 1 || b.Status() == nil || !strings.Contains(b.coverageLine(), "1 missing") {
		t.Fatalf("short read unreported: %+v", b.coverage)
	}
	calls = 0
	if err := b.refreshAt(context.Background(), end.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if calls != 4 || b.Status() != nil || len(b.store.Items) != 2 || !b.store.Items[0].Timestamp.Equal(late) || !b.cacheComplete {
		t.Fatalf("late record not recovered: calls=%d coverage=%+v status=%v", calls, b.coverage, b.Status())
	}
}

func TestPendingGapDoesNotBlockNewStreamsOrAdvanceOnFailure(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	c := Collector{Limit: 3, MaxQueries: 1, Query: uniformLogs(start, time.Minute, 10, &calls)}
	b := NewBroker(c, "test", "demo-shop", "east", 10*time.Minute, time.Second, 10)
	inventory := b.viewerInventory(nil, nil, nil)
	if err := b.refreshAt(context.Background(), start.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if items, err := inventory(context.Background()); err != nil || len(items) != 1 {
		t.Fatalf("missing new source %v: %v", items, err)
	}
	if _, err := inventory(context.Background()); err == nil {
		t.Fatal("failed to report pending history")
	}
	gap, previous := b.coverage.pending[0], b.lastEnd
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := b.refreshAt(ctx, previous.Add(time.Minute)); !errors.Is(err, context.Canceled) || b.lastEnd != previous ||
		len(b.coverage.pending) != 1 || b.coverage.pending[0] != gap || calls != 1 {
		t.Fatalf("cancelled request moved cursor: %v", err)
	}
}
