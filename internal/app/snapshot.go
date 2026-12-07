package app

import (
	"fmt"
	"time"
)

// snapshotBounds uses a half-open UTC interval, the collector's existing
// convention, so adjacent incident exports neither overlap nor leave gaps.
func snapshotBounds(from, to string, once, sinceSet bool) (time.Time, time.Time, error) {
	var zero time.Time
	if from == "" && to == "" {
		return zero, zero, nil
	}
	if from == "" || to == "" || !once {
		return zero, zero, fmt.Errorf("--from and --to must be supplied together with --once or --no-follow")
	}
	if sinceSet {
		return zero, zero, fmt.Errorf("--from and --to cannot be combined with --since")
	}
	start, err := time.Parse(time.RFC3339Nano, from)
	if err != nil || start.IsZero() {
		return zero, zero, fmt.Errorf("--from must be RFC3339 with timezone, such as 2026-01-20T14:00:00Z")
	}
	end, err := time.Parse(time.RFC3339Nano, to)
	if err != nil {
		return zero, zero, fmt.Errorf("--to must be RFC3339 with timezone, such as 2026-01-20T14:15:00Z")
	}
	if !end.After(start) || end.Sub(start) > 30*24*time.Hour {
		return zero, zero, fmt.Errorf("--to must be after --from, and the range cannot exceed 30 days")
	}
	return start.UTC(), end.UTC(), nil
}
