package dynatrace

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// CountLogs uses the same scope, target predicate and exact time interval
// as the raw query. Give the single aggregate row room to avoid AtLimit.
func (c *Client) CountLogs(ctx context.Context, namespace, cluster string, from, to time.Time, workloads, pods []string) (int64, error) {
	q := logScope(namespace, cluster, workloads, pods) + "\n| summarize total = count()"
	res, err := c.QueryDQL(ctx, q, from, to, 2)
	if err != nil {
		return 0, err
	}
	if len(res.Records) != 1 || res.AtLimit || len(res.Warnings) > 0 {
		return 0, fmt.Errorf("incomplete Grail log count")
	}
	n, err := strconv.ParseInt(fmt.Sprint(res.Records[0]["total"]), 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid Grail log count")
	}
	return n, nil
}
