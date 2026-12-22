# DynaR release history

## v0.4.31
- Logs with a date and time zone now show the clock and level in separate columns. The inspector and exports keep the original line.
- Issue Radar groups matching errors across time zones. Select an issue to find other occurrences without searching for a specific timestamp.

## v0.4.30
- DynaR loads the newest logs first and retries unfinished time ranges as live polling continues. The pickers show pending ranges and evictions.
- Use --verify-counts to compare downloaded records with a separate Grail count when query capacity allows. Snapshot summaries go to stderr.
- Pages now hold up to 5,000 logs by default. The viewer keeps up to 100,000 records. Windows split panes inherit your limits.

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
