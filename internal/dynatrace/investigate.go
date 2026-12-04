package dynatrace

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/fernandocpaz/tailg/pkg/logui"
)

const (
	investigationMaxWindow  = 2 * time.Hour
	investigationMinSample  = 20
	investigationGroupLimit = 256
)

type investigationBucket struct {
	total, failed, measured uint64
	p95                     time.Duration
	trace                   string
	at                      time.Time
}

func queryScope(r logui.InvestigationRequest) (string, error) {
	if r.Cluster == "" || r.Namespace == "" {
		return "", errors.New("Select an exact cluster and namespace before investigating.")
	}
	if r.Service == "" && (r.Workload == "" || r.Workload == "unknown") {
		return "", errors.New("Select a known workload or service before investigating.")
	}
	for _, value := range []string{r.Cluster, r.Namespace, r.Workload, r.Service} {
		if len(value) > 512 || strings.ContainsFunc(value, unicode.IsControl) {
			return "", errors.New("The selected scope contains invalid attributes.")
		}
	}
	scope := "k8s.cluster.name == " + strconv.Quote(r.Cluster) + " and k8s.namespace.name == " + strconv.Quote(r.Namespace)
	if r.Service != "" {
		return scope + " and service.name == " + strconv.Quote(r.Service), nil
	}
	fields := []string{"k8s.workload.name", "k8s.deployment.name", "k8s.statefulset.name", "k8s.daemonset.name", "k8s.job.name", "k8s.cronjob.name"}
	matches := make([]string, 0, len(fields))
	for _, field := range fields {
		matches = append(matches, field+" == "+strconv.Quote(r.Workload))
	}
	return scope + " and (" + strings.Join(matches, " or ") + ")", nil
}

func investigationDQL(scope string, r logui.InvestigationRequest, group string) string {
	timestamp := func(at time.Time) string {
		return "toTimestamp(" + strconv.Quote(at.UTC().Format(time.RFC3339Nano)) + ")"
	}
	from, to := timestamp(r.From), timestamp(r.To)
	baseline := timestamp(r.From.Add(-r.To.Sub(r.From)))
	q := "fetch spans\n| filter request.is_root_span == true and (" + scope + ")" +
		"\n| filter start_time >= " + baseline + " and start_time < " + to +
		"\n| fieldsAdd period = if(start_time >= " + from + ", \"incident\", else: \"baseline\"), nanos = toLong(duration)"
	groupBy, labelField := "period", ""
	if group != "" {
		attr := "k8s.pod.name"
		if group == "Route" {
			attr = "http.route"
		} // Never fall back to raw URLs or parameters.
		q += "\n| filter isNotNull(" + attr + ") and " + attr + " != \"\"\n| fieldsAdd label = " + attr
		groupBy += ", label"
		labelField = ", label"
	}
	q += "\n| summarize { requests=count(), failed=countIf(request.is_failed == true), measured=countIf(isNotNull(nanos)), p95_ns=percentile(nanos, 95), example=takeMax(if(isNotNull(trace.id) and isNotNull(nanos), record(rank=nanos, trace_id=toString(trace.id), trace_at=toString(start_time)))) }, by: {" + groupBy + "}" +
		"\n| fieldsFlatten example\n| fields period" + labelField + ", requests, failed, measured, p95_ns, trace_id=example.trace_id, trace_at=example.trace_at"
	if group != "" {
		q += "\n| sort requests desc, period asc, label asc\n| limit " + strconv.Itoa(investigationGroupLimit+1)
	}
	return q
}

func parseInvestigationBucket(row map[string]any) (investigationBucket, bool) {
	var b investigationBucket
	for key, dst := range map[string]*uint64{"requests": &b.total, "failed": &b.failed, "measured": &b.measured} {
		n, err := strconv.ParseUint(spanText(row, key), 10, 64)
		if err != nil {
			return b, false
		}
		*dst = n
	}
	if b.total == 0 || b.failed > b.total || b.measured > b.total {
		return b, false
	}
	if b.measured > 0 {
		nanos, err := strconv.ParseFloat(spanText(row, "p95_ns"), 64)
		if err != nil || !(nanos >= 0 && nanos < float64(1<<63)) {
			return b, false
		}
		b.p95 = time.Duration(nanos)
	}
	id := strings.ToLower(spanText(row, "trace_id"))
	at, err := spanTime(row["trace_at"])
	if err == nil && validHexID(id, 16) {
		b.trace, b.at = id, at
	}
	return b, true
}

func (b investigationBucket) summary(ok bool) string {
	if !ok {
		return "—"
	}
	latency := "—"
	if b.measured >= investigationMinSample {
		latency = b.p95.Round(time.Microsecond).String()
	}
	return fmt.Sprintf("%d / %.1f%% / %s", b.total, 100*float64(b.failed)/float64(b.total), latency)
}

type groupComparison struct {
	label                  string
	incident, baseline     investigationBucket
	incidentOK, baselineOK bool
}

func (g groupComparison) rank() float64 {
	if !g.baselineOK || g.baseline.total < investigationMinSample || g.incident.total < investigationMinSample {
		return 0
	}
	failureDelta := float64(g.incident.failed)/float64(g.incident.total) - float64(g.baseline.failed)/float64(g.baseline.total)
	latencyDelta := 0.0
	if g.incident.measured >= investigationMinSample && g.baseline.measured >= investigationMinSample && g.baseline.p95 > 0 {
		latencyDelta = math.Max(0, math.Log2(float64(g.incident.p95)/float64(g.baseline.p95)))
	}
	return 4*math.Max(0, failureDelta) + latencyDelta
}

func investigationGroups(result Result) ([]groupComparison, bool) {
	pairs := map[string]groupComparison{}
	partial := result.AtLimit || len(result.Warnings) > 0
	for _, row := range result.Records {
		label, period := spanText(row, "label"), spanText(row, "period")
		b, ok := parseInvestigationBucket(row)
		if !ok || (period != "incident" && period != "baseline") {
			partial = true
			continue
		}
		pair := pairs[label]
		pair.label = label
		if period == "incident" {
			if pair.incidentOK {
				partial = true
			}
			pair.incident, pair.incidentOK = b, true
		} else {
			if pair.baselineOK {
				partial = true
			}
			pair.baseline, pair.baselineOK = b, true
		}
		pairs[label] = pair
	}
	groups := make([]groupComparison, 0, len(pairs))
	for _, pair := range pairs {
		groups = append(groups, pair)
	}
	// Do not rank apparently abnormal groups from incomplete telemetry.
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if !partial && a.rank() != b.rank() {
			return a.rank() > b.rank()
		}
		if a.incident.failed != b.incident.failed {
			return a.incident.failed > b.incident.failed
		}
		if a.incident.total != b.incident.total {
			return a.incident.total > b.incident.total
		}
		return a.label < b.label
	})
	return groups, partial
}

func (c *Client) QueryInvestigation(ctx context.Context, r logui.InvestigationRequest) (logui.InvestigationResult, error) {
	var out logui.InvestigationResult
	scope, err := queryScope(r)
	if err != nil {
		return out, err
	}
	width := r.To.Sub(r.From)
	if r.From.IsZero() || width <= 0 || width > investigationMaxWindow {
		return out, errors.New("Choose an incident window of 2 hours or less in F12.")
	}
	type section struct {
		result Result
		err    error
	}
	kinds := []string{"", "Pod", "Route"}
	finished := make(chan int, len(kinds))
	sections := make([]section, len(kinds))
	for i, kind := range kinds {
		go func(i int, kind string) {
			apiLimit := 3
			if kind != "" {
				apiLimit = investigationGroupLimit + 1
			}
			result, err := c.QueryDQL(ctx, investigationDQL(scope, r, kind), r.From.Add(-width), r.To, apiLimit)
			sections[i] = section{result, err}
			finished <- i
		}(i, kind)
	}
	for range kinds {
		<-finished
	}
	if ctx.Err() != nil {
		return out, errors.New("Dynatrace comparison timed out or was cancelled. Try a shorter F12 window.")
	}
	if sections[0].err != nil {
		return out, errors.New("Request data unavailable. Check Grail access and storage:spans:read.")
	}
	partialSections := []string{}
	unavailable := []string{}
	low := false
	for i, kind := range kinds {
		name := kind
		if name == "" {
			name = "Overall"
		}
		if sections[i].err != nil {
			unavailable = append(unavailable, name)
			continue
		}
		groups, partial := investigationGroups(sections[i].result)
		if partial {
			partialSections = append(partialSections, name)
		}
		if i == 0 && len(groups) == 0 {
			out.Notices = append(out.Notices, "No request spans available in either window; this does not mean no traffic.")
			continue
		}
		rendered := 0
		for _, g := range groups {
			if i > 0 && !g.incidentOK {
				continue
			}
			if rendered >= 5 {
				break
			}
			label := name
			if kind != "" {
				label += ": " + g.label
			}
			if !g.incidentOK || !g.baselineOK || g.incident.measured < investigationMinSample || g.baseline.measured < investigationMinSample {
				low = true
			}
			trace, at := g.incident.trace, g.incident.at
			if at.Before(r.From) || !at.Before(r.To) {
				trace, at = "", time.Time{}
			}
			out.Rows = append(out.Rows, logui.InvestigationRow{Label: label, Incident: g.incident.summary(g.incidentOK), Baseline: g.baseline.summary(g.baselineOK), TraceID: trace, TraceAt: at})
			rendered++
		}
	}
	if len(partialSections) > 0 {
		out.Notices = append(out.Notices, "Incomplete or sampled results: "+strings.Join(partialSections, ", ")+".")
	}
	if len(unavailable) > 0 {
		out.Notices = append(out.Notices, "Could not load: "+strings.Join(unavailable, ", ")+".")
	}
	if low {
		out.Notices = append(out.Notices, "— = unavailable or fewer than 20 durations for p95.")
	}
	return out, nil
}

// QueryInvestigationDeployments reports only explicitly recorded deployment
// events on the same scope and baseline/incident window. It doesn't infer
// deployment times from restarting pods or claim a causal relationship.
func (c *Client) QueryInvestigationDeployments(ctx context.Context, r logui.InvestigationRequest) ([]string, error) {
	scope, err := queryScope(r)
	if err != nil {
		return nil, err
	}
	width := r.To.Sub(r.From)
	if r.From.IsZero() || width <= 0 || width > investigationMaxWindow {
		return nil, errors.New("Choose an incident window of 2 hours or less in F12.")
	}
	if r.Workload != "" { // CI/CD events typically carry a workload rather than an APM service.
		r.Service = ""
		scope, err = queryScope(r)
		if err != nil {
			return nil, err
		}
	}
	q := "fetch events\n| filter event.kind == \"SDLC_EVENT\" and event.type == \"deployment\" and event.status == \"finished\"" +
		"\n| filter (" + scope + ")\n| fields timestamp, event.id, cicd.deployment.name, cicd.deployment.status\n| sort timestamp desc\n| limit 6"
	result, err := c.QueryDQL(ctx, q, r.From.Add(-width), r.To, 6)
	if err != nil {
		return nil, errors.New("Deployment events unavailable. Check Grail event access and storage:events:read.")
	}
	var rows []string
	incomplete := result.AtLimit || len(result.Warnings) > 0
	for _, row := range result.Records {
		if len(rows) == 5 {
			incomplete = true
			break
		}
		at, err := spanTime(row["timestamp"])
		if err != nil || at.Before(r.From.Add(-width)) || !at.Before(r.To) {
			incomplete = true
			continue
		}
		period := "incident"
		if at.Before(r.From) {
			period = "baseline"
		}
		name := spanText(row, "cicd.deployment.name")
		if name == "" {
			name = "Deployment"
		}
		status := spanText(row, "cicd.deployment.status")
		rows = append(rows, fmt.Sprintf("%s UTC · %s · %s %s", at.UTC().Format("Jan 02 15:04:05"), period, name, status))
	}
	if len(rows) == 0 {
		rows = append(rows, "No matching deployment events recorded; this does not rule out a rollout.")
	}
	if incomplete {
		rows = append(rows, "Results may be partial; at most five markers are shown.")
	}
	return rows, nil
}
