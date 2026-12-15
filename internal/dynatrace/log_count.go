package dynatrace

import (
	"context"
	"fmt"
	"math"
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
	switch total := res.Records[0]["total"].(type) {
	case float64:
		// JSON numbers are decoded as float64. Only accept whole counts in
		// the range where neighboring integers are still distinguishable.
		if total >= 0 && total < 1<<53 && math.Trunc(total) == total {
			return int64(total), nil
		}
	case string:
		if n, err := strconv.ParseInt(total, 10, 64); err == nil && n >= 0 {
			return n, nil
		}
	}
	return 0, fmt.Errorf("invalid Grail log count")
}
