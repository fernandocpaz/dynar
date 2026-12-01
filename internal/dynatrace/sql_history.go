package dynatrace

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/fernandocpaz/tailg/pkg/logui"
)

func sqlHistoryDQL(span logui.Span) (string, error) {
	if span.SQLStatement == "" || span.ServiceName == "" || span.ClusterName == "" || span.NamespaceName == "" {
		return "", fmt.Errorf("the span must include SQL text, service, cluster, and namespace")
	}
	for _, value := range []string{span.SQLStatement, span.ServiceName, span.ClusterName, span.NamespaceName} {
		if strings.ContainsFunc(value, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}) {
			return "", fmt.Errorf("span attributes contain unsupported control characters")
		}
	}
	return "fetch spans" +
		"\n| filter span.kind == \"client\" and isNotNull(duration)" +
		"\n| filter service.name == " + strconv.Quote(span.ServiceName) +
		" and k8s.cluster.name == " + strconv.Quote(span.ClusterName) +
		" and k8s.namespace.name == " + strconv.Quote(span.NamespaceName) +
		"\n| fieldsAdd sql_text = if(isNull(db.query.text) or db.query.text == \"\", db.statement, else: db.query.text)" +
		"\n| filter sql_text == " + strconv.Quote(span.SQLStatement) +
		"\n| fieldsAdd elapsed_ns = toLong(duration)" +
		"\n| summarize calls = count(), failures = countIf(span.status_code == \"error\"), median_ns = percentile(elapsed_ns, 50), p95_ns = percentile(elapsed_ns, 95), max_ns = max(elapsed_ns)", nil
}

func (c *Client) QuerySQLHistory(ctx context.Context, span logui.Span) (string, error) {
	query, err := sqlHistoryDQL(span)
	if err != nil {
		return "", err
	}
	if span.Start.IsZero() {
		return "", fmt.Errorf("span start time is missing")
	}
	result, err := c.QueryDQL(ctx, query, span.Start.Add(-24*time.Hour), span.Start, 2)
	if err != nil {
		return "", fmt.Errorf("Dynatrace could not complete the spans query")
	}
	const heading = "Previous 24h · matched on captured SQL text"
	if len(result.Records) == 0 || spanText(result.Records[0], "calls") == "0" {
		return heading + "\nNo matching retained spans.", nil
	}
	row := result.Records[0]
	count, countErr := strconv.ParseUint(spanText(row, "calls"), 10, 64)
	failures, failErr := strconv.ParseUint(spanText(row, "failures"), 10, 64)
	if countErr != nil || failErr != nil || count == 0 || failures > count {
		return "", fmt.Errorf("Dynatrace returned invalid execution counts")
	}
	durations := make([]time.Duration, 0, 3)
	for _, field := range []string{"median_ns", "p95_ns", "max_ns"} {
		nanos, err := strconv.ParseFloat(spanText(row, field), 64)
		if err != nil || !(nanos >= 0 && nanos < float64(1<<63)) {
			return "", fmt.Errorf("Dynatrace returned invalid durations")
		}
		durations = append(durations, time.Duration(nanos).Round(time.Microsecond))
	}
	summary := fmt.Sprintf("%s\n%d observed calls · %d errors (%.1f%%)\nMedian %s · p95 %s · max %s",
		heading, count, failures, 100*float64(failures)/float64(count), durations[0], durations[1], durations[2])
	if result.AtLimit || len(result.Warnings) > 0 {
		summary += "\nDynatrace returned warnings or partial results."
	}
	return summary, nil
}
