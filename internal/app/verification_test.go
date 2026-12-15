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

	"github.com/fernandocpaz/dynar/internal/dynatrace"
)

func TestVerifiedSnapshotCountsBeforeLocalFilters(t *testing.T) {
	t.Setenv("DYNAR_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("DYNAR_EXAMPLE_TOKEN", "test-token")
	const start = "2026-01-01T12:00:00Z"
	const end = "2026-01-01T12:05:00Z"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		calls++
		q, _ := request["query"].(string)
		if !strings.Contains(q, `k8s.namespace.name == "demo-shop"`) || !strings.Contains(q, `k8s.cluster.name == "east"`) ||
			request["defaultTimeframeStart"] != start || request["defaultTimeframeEnd"] != end {
			t.Errorf("scope changed: %v", request)
		}
		if strings.Contains(q, "summarize total = count()") {
			if strings.Contains(q, "| limit") {
				t.Errorf("count must not inherit log limit: %q", q)
			}
			fmt.Fprint(w, `{"state":"SUCCEEDED","result":{"records":[{"total":"2"}]}}`)
			return
		}
		if !strings.Contains(q, "sort timestamp desc") {
			t.Errorf("wrong direction: %s", q)
		}
		fmt.Fprint(w, `{"state":"SUCCEEDED","result":{"records":[{"timestamp":"2026-01-01T12:01:00Z","content":"second","loglevel":"INFO"},{"timestamp":"2026-01-01T12:00:00Z","content":"first","loglevel":"ERROR"}]}}`)
	}))
	defer server.Close()
	t.Setenv("DYNAR_EXAMPLE_URL", server.URL)
	var out, stderr bytes.Buffer
	code := Run(context.Background(), []string{"--source", "example", "-n", "demo-shop", "--cluster", "east", "--once", "--from", start, "--to", end, "--level", "ERROR", "--output", "ndjson", "--verify-counts"}, &out, &stderr)
	if code != 0 || calls != 2 || !strings.Contains(stderr.String(), "2/2 Grail") || !strings.Contains(stderr.String(), "1 filtered") ||
		!json.Valid(out.Bytes()) || !strings.Contains(out.String(), "first") || strings.Contains(out.String(), "second") {
		t.Fatalf("code=%d, calls=%d, stderr=%q stdout=%q", code, calls, stderr.String(), out.String())
	}
}

func TestTimeRangeVerifiesScopedPredicateAndRejectsSampledCount(t *testing.T) {
	const pod = "shop-1"
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		q, _ := request["query"].(string)
		if !strings.Contains(q, `k8s.pod.name == "shop-1"`) {
			t.Errorf("pod missing: %s", q)
		}
		if strings.Contains(q, "summarize") {
			fmt.Fprint(w, `{"state":"SUCCEEDED","result":{"records":[{"total":1000}],"metadata":{"grail":{"sampled":true}}}}`)
			return
		}
		fmt.Fprint(w, `{"state":"SUCCEEDED","result":{"records":[{"timestamp":"2026-01-01T11:59:05Z","k8s.pod.name":"shop-1","content":"shop log"}]}}`)
	}))
	defer server.Close()
	client, err := dynatrace.NewClient(server.URL, dynatrace.Credentials{Token: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	c := Collector{Limit: 20, MaxQueries: 3, Query: client.Query, Count: func(context.Context, string, string, time.Time, time.Time) (int64, error) {
		t.Fatal("called unscoped count")
		return 0, nil
	}}
	b := NewBroker(c, "demo", "demo-shop", "east", time.Minute, time.Second, 10)
	result, err := b.LoadTimeRange(context.Background(), client, nil, map[string]bool{pod: true}, now.Add(-time.Minute), now, true)
	if err != nil || len(result.Events) != 1 || !strings.Contains(result.Warning, "count unavailable") || strings.Contains(result.Warning, "1000") {
		t.Fatalf("sampled count treated as exact: %v, %v", result, err)
	}
}
