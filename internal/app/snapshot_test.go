package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFixedSnapshotWithOffsetAndExclusiveEnd(t *testing.T) {
	t.Setenv("DYNAR_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("DYNAR_EXAMPLE_TOKEN", "fictional-test-token")
	const from = "2026-01-20T14:00:00Z"
	const to = "2026-01-20T14:15:00Z"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/platform/storage/query/v1/query:execute" {
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var query map[string]any
		if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
			t.Error(err)
		}
		if query["defaultTimeframeStart"] != from || query["defaultTimeframeEnd"] != to {
			t.Errorf("wanted exact UTC range, got %#v", query)
		}
		fmt.Fprintf(w, `{"state":"SUCCEEDED","result":{"records":[{"timestamp":%q,"content":"start boundary"},{"timestamp":%q,"content":"end boundary"}]}}`, from, to)
	}))
	defer server.Close()
	t.Setenv("DYNAR_EXAMPLE_URL", server.URL)
	var out, errout bytes.Buffer
	code := Run(context.Background(), []string{"-n", "demo-shop", "--source", "example", "--once",
		"--from", "2026-01-20T09:00:00-05:00", "--to", to, "--output", "ndjson"}, &out, &errout)
	if code != 0 || !strings.Contains(out.String(), "start boundary") ||
		strings.Contains(out.String(), "end boundary") || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, &out, &errout)
	}
}

func TestRejectInvalidFixedSnapshots(t *testing.T) {
	const from = "2026-01-20T14:00:00Z"
	const to = "2026-01-20T14:15:00Z"
	for _, tc := range []struct {
		from, to    string
		once, since bool
	}{
		{from, "", true, false},
		{"", to, true, false},
		{from, to, false, false},
		{from, to, true, true},
		{"2026-01-20T14:00:00", to, true, false},
		{to, from, true, false},
		{from, from, true, false},
		{from, "2026-03-20T14:00:00Z", true, false},
	} {
		if _, _, err := snapshotBounds(tc.from, tc.to, tc.once, tc.since); err == nil {
			t.Errorf("accepted invalid range: %#v", tc)
		}
	}
	if a, b, err := snapshotBounds("", "", false, true); err != nil || a != (time.Time{}) || b != (time.Time{}) {
		t.Fatalf("changed rolling-window behavior: %v, %v, %v", a, b, err)
	}
}
