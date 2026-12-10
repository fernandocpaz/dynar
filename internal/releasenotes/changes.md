# DynaR release history

## v0.4.29
- Investigate and bookmark an F8 issue in its own cluster and namespace. Identical issues in different scopes stay separate; issues without scope won’t start a query.

## v0.4.28
- Press B in Investigate to save an incident locally and reopen the same scope, time window, and optional trace from `dynar bookmark list`.

## v0.4.27
- See What's New on first interactive launch, in `dynar update --check`, or anytime with `dynar whats-new`.
- Pull the exact log window from an incident with `--once --from ... --to ...`. Timestamps accept offsets and results can be exported as NDJSON.

## v0.4.26
- Documentation, default example settings, and test fixtures now use fictional environments and telemetry.

## v0.4.25
- Press Alt+I on a log, issue, or span to compare the incident with the previous window. Drill into example traces and check reported deployments.
