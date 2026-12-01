package dynatrace

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fernandocpaz/tailg/pkg/logui"
)

func TestQuerySQLHistory(t *testing.T) {
	start := time.Date(2026, 12, 1, 2, 42, 38, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request["defaultTimeframeStart"] != start.Add(-24*time.Hour).Format(time.RFC3339Nano) ||
			request["defaultTimeframeEnd"] != start.Format(time.RFC3339Nano) {
			t.Errorf("wrong history window: %v", request)
		}
		query, _ := request["query"].(string)
		for _, expected := range []string{`service.name == "encounter"`, `k8s.cluster.name == "cluster"`, `k8s.namespace.name == "ns"`, `sql_text == "SELECT \"value\""`} {
			if !strings.Contains(query, expected) {
				t.Errorf("missing scoped condition %q", expected)
			}
		}
		_, _ = w.Write([]byte(`{"state":"SUCCEEDED","result":{"records":[{"calls":10,"failures":1,"median_ns":1000000,"p95_ns":80000000,"max_ns":100000000}]}}`))
	}))
	defer server.Close()

	client, err := NewSpansClient(server.URL, Credentials{Token: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	summary, err := client.QuerySQLHistory(context.Background(), logui.Span{
		Start: start, ServiceName: "encounter", ClusterName: "cluster", NamespaceName: "ns", SQLStatement: `SELECT "value"`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "10 observed calls · 1 errors (10.0%)") ||
		!strings.Contains(summary, "Median 1ms · p95 80ms · max 100ms") {
		t.Fatalf("unexpected history: %s", summary)
	}
}
