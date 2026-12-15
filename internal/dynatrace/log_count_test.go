package dynatrace

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCountLogsNumericAndStringTotals(t *testing.T) {
	for _, tc := range []struct {
		value   string
		want    int64
		invalid bool
	}{
		{"0", 0, false},
		{"1000000", 1000000, false},
		{"1.234567e6", 1234567, false},
		{`"9007199254740993"`, 9007199254740993, false},
		{"-1", 0, true},
		{"1000000.5", 0, true},
		{"9007199254740993", 0, true}, // Inexact after default float64 decoding.
		{"null", 0, true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"state":"SUCCEEDED","result":{"records":[{"total":%s}]}}`, tc.value)
			}))
			defer server.Close()
			client, err := NewClient(server.URL, Credentials{Token: "test"})
			if err != nil {
				t.Fatal(err)
			}
			end := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			got, err := client.CountLogs(context.Background(), "demo-shop", "east", end.Add(-time.Hour), end, nil, nil)
			if got != tc.want || (err != nil) != tc.invalid {
				t.Fatalf("got %d, %v for %s", got, err, tc.value)
			}
		})
	}
}
