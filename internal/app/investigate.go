package app

import (
	"context"

	"github.com/fernandocpaz/dynar/internal/dynatrace"
	"github.com/fernandocpaz/tailg/pkg/logui"
)

func investigationCallback(client *dynatrace.Client) func(context.Context, logui.InvestigationRequest) (logui.InvestigationResult, error) {
	if client == nil {
		return nil
	}
	return client.QueryInvestigation
}

// Deployments use a separate OAuth token; a missing event scope never blocks spans.
func investigationDeploymentsCallback(spans *dynatrace.Client) func(context.Context, logui.InvestigationRequest) ([]string, error) {
	if spans == nil {
		return nil
	}
	events, err := dynatrace.NewClient(spans.BaseURL, spans.Credentials)
	if err != nil {
		return nil
	}
	events.OAuthScopes = "storage:buckets:read storage:events:read"
	return events.QueryInvestigationDeployments
}
