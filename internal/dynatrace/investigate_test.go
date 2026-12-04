package dynatrace

import (
	"context"
	"encoding/json"
	"github.com/fernandocpaz/tailg/pkg/logui"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestInvestigateGrailClient(t *testing.T) {
	from := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	to := from.Add(15 * time.Minute)
	trace := "123456789012345678901234567890ab"
	var calls atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if r.URL.Path != "/platform/storage/query/v1/query:execute" || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("unexpected authenticated endpoint")
		}
		if body["defaultTimeframeStart"] != "2026-12-04T09:45:00Z" || body["defaultTimeframeEnd"] != "2026-12-04T10:15:00Z" {
			t.Errorf("wrong time range: %v", body)
		}
		q := body["query"].(string)
		for _, want := range []string{`request.is_root_span == true`, `k8s.cluster.name == "prod"`, `k8s.namespace.name == "app"`, `k8s.workload.name == "checkout"`, `toTimestamp("2026-12-04T10:00:00Z")`, `start_time < toTimestamp("2026-12-04T10:15:00Z")`} {
			if !strings.Contains(q, want) {
				t.Errorf("query missing %s", want)
			}
		}
		if strings.Contains(q, "url.path") || strings.Contains(q, "db.query") {
			t.Error("query includes unneeded fields")
		}
		if strings.Contains(q, "label = http.route") {
			http.Error(w, "not enabled", http.StatusForbidden)
			return
		}
		label := ""
		if strings.Contains(q, "label = k8s.pod.name") {
			label = "checkout-abc"
		}
		rows := []map[string]any{
			{"period": "incident", "label": label, "requests": float64(80), "failed": float64(20), "measured": float64(80), "p95_ns": float64(800000000), "trace_id": trace, "trace_at": from.Add(time.Minute).Format(time.RFC3339)},
			{"period": "baseline", "label": label, "requests": float64(10), "failed": float64(0), "measured": float64(10), "p95_ns": float64(10000)},
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "SUCCEEDED", "result": map[string]any{"records": rows, "metadata": map[string]any{"grail": map[string]any{"sampled": label != ""}}}})
	}))
	defer h.Close()
	c, err := NewSpansClient(h.URL, Credentials{Token: "test"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.QueryInvestigation(context.Background(), logui.InvestigationRequest{Namespace: "app", Cluster: "prod", Workload: "checkout", From: from, To: to})
	if err != nil || len(got.Rows) != 2 || calls.Load() != 3 {
		t.Fatalf("got %+v, %v; queries %d", got, err, calls.Load())
	}
	if got.Rows[0].Incident != "80 / 25.0% / 800ms" || got.Rows[0].Baseline != "10 / 0.0% / —" || got.Rows[0].TraceID != trace {
		t.Fatalf("bad overall row %+v", got.Rows[0])
	}
	notices := strings.Join(got.Notices, " ")
	for _, want := range []string{"sampled results: Pod", "Could not load: Route", "fewer than 20"} {
		if !strings.Contains(notices, want) {
			t.Errorf("missing %q in %q", want, notices)
		}
	}
}

func TestInvestigationRejectsUnknownClusterAndWideWindow(t *testing.T) {
	now := time.Now()
	c := &Client{}
	for _, req := range []logui.InvestigationRequest{{Namespace: "app", Workload: "api", From: now.Add(-time.Hour), To: now}, {Namespace: "app", Cluster: "prod", Workload: "api", From: now.Add(-3 * time.Hour), To: now}} {
		if _, err := c.QueryInvestigation(context.Background(), req); err == nil {
			t.Errorf("unbounded query allowed: %+v", req)
		}
	}
}

func TestInvestigationDeploymentMarkersStayInScope(t *testing.T) {
	from := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	to := from.Add(15 * time.Minute)
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		q := body["query"].(string)
		for _, want := range []string{`fetch events`, `event.type == "deployment"`, `event.status == "finished"`, `k8s.cluster.name == "prod"`, `k8s.namespace.name == "app"`, `k8s.workload.name == "checkout"`} {
			if !strings.Contains(q, want) {
				t.Errorf("query missing %s", want)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "SUCCEEDED", "result": map[string]any{"records": []map[string]any{
			{"timestamp": from.Add(-time.Minute).Format(time.RFC3339), "cicd.deployment.name": "demo deploy", "cicd.deployment.status": "succeeded"},
			{"timestamp": to.Format(time.RFC3339), "cicd.deployment.name": "outside the incident"},
		}}})
	}))
	defer h.Close()
	c, err := NewClient(h.URL, Credentials{Token: "test"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := c.QueryInvestigationDeployments(context.Background(), logui.InvestigationRequest{Namespace: "app", Cluster: "prod", Workload: "checkout", Service: "Checkout API", From: from, To: to})
	if err != nil || len(rows) != 2 || !strings.Contains(rows[0], "baseline · demo deploy succeeded") || strings.Contains(strings.Join(rows, " "), "outside the incident") {
		t.Fatalf("got %v, %v", rows, err)
	}
}
