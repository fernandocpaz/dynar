package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fernandocpaz/tailg/pkg/logui"
)

func TestIncidentBookmarkRoundTrip(t *testing.T) {
	from := time.Date(2026, 1, 20, 9, 0, 0, 123, time.FixedZone("Example", -5*60*60))
	req := logui.InvestigationRequest{
		Source: "example", Cluster: "c1", Namespace: "demo-shop", Workload: "checkout", Service: "orders",
		From: from, To: from.Add(15 * time.Minute), TraceID: strings.Repeat("a", 32), TraceAt: from.Add(time.Minute),
	}
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("DYNAR_CONFIG", path)
	store := bookmarkStore(path + ".bookmarks")
	id, err := store.save(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.load(id)
	if err != nil {
		t.Fatal(err)
	}
	got := b.request()
	if got.Source != req.Source || got.Cluster != req.Cluster || got.Namespace != req.Namespace ||
		got.Service != req.Service || got.Workload != req.Workload || got.TraceID != req.TraceID ||
		!got.TraceAt.Equal(req.TraceAt) || !got.From.Equal(req.From) || !got.To.Equal(req.To) ||
		got.From.Location() != time.UTC {
		t.Fatalf("request did not round trip: %+v", got)
	}
	var out, stderr bytes.Buffer
	if code := Run(context.Background(), []string{"bookmark", "list"}, &out, &stderr); code != 0 ||
		!strings.Contains(out.String(), id+"  2026-01-20T14:00:00Z") || stderr.Len() != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, &out, &stderr)
	}
	if code := Run(context.Background(), []string{"bookmark", "delete", id}, &out, &stderr); code != 0 {
		t.Fatalf("delete failed: %d, %s", code, &stderr)
	}
	if _, err := store.load(id); !os.IsNotExist(err) {
		t.Fatalf("bookmark still exists: %v", err)
	}
}

func TestIncidentBookmarkValidationAndMetadataOnly(t *testing.T) {
	store := bookmarkStore(filepath.Join(t.TempDir(), "bookmarks"))
	req := logui.InvestigationRequest{Source: "example", Cluster: "c1", Namespace: "demo-shop", Workload: "checkout",
		From: time.Now().UTC(), TraceID: "not-a-trace", TraceAt: time.Now()}
	req.To = req.From.Add(time.Minute)
	id, err := store.save(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.load(id)
	if err != nil || b.TraceID != "" || !b.TraceAt.IsZero() {
		t.Fatalf("trace should be omitted: %+v %v", b, err)
	}
	raw, err := os.ReadFile(filepath.Join(string(store), id+".json"))
	if err != nil || strings.Contains(string(raw), "not-a-trace") ||
		strings.Contains(string(raw), "trace_at") {
		t.Fatalf("unexpected persisted fields: %q %v", raw, err)
	}
	if _, err := store.path("../config"); err == nil {
		t.Fatal("unsafe ID accepted")
	}
	req.Cluster = ""
	if _, err := store.save(req); err == nil {
		t.Fatal("ambiguous scope saved")
	}
	req.Cluster = "c1"
	req.To = req.From.Add(3 * time.Hour)
	if _, err := store.save(req); err == nil {
		t.Fatal("overlong window saved")
	}
}
