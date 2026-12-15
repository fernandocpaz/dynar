# DynaR

**DynaR** is a standalone, read-only Go CLI for browsing Dynatrace Grail logs in a Kubernetes namespace. **Its interactive picker and log viewer now use tailg's actual shared engine**, not a parallel imitation. The DynaR binary and releases remain independent. It is separate from [tailg](https://github.com/fernandocpaz/tailg): it does **not** require `kubectl` or a Kubernetes connection.

## First installation (Windows)

Download **[DynaR-Setup.exe](https://github.com/fernandocpaz/dynar/releases/latest/download/DynaR-Setup.exe)** from the latest GitHub release and run it. The offline setup selects the native Windows x64 or ARM64 binary, installs into `%LOCALAPPDATA%\Programs\DynaR`, adds it to your user PATH, and creates a Start menu shortcut. Administrator rights, Go, tailg, and kubectl are not required.

Open a new terminal and run:

```powershell
dynar version
dynar -n demo-shop --monitor
```

DynaR's own first-run setup prompts for your Dynatrace URL and credentials if they are missing. The installer does not request, transmit, or remove these settings. Subsequent releases are installed with `dynar update`; you do not need to download Setup again. Uninstall through Windows Installed apps; configuration and credentials are preserved. If another copy of DynaR is already on PATH, use `Get-Command dynar -All` to identify it before installing. The setup is not currently code signed, so Windows may display an unknown-publisher or SmartScreen warning; consult your organization's software policy.

For Linux and macOS, the [release assets](https://github.com/fernandocpaz/dynar/releases/latest) include portable native binaries. The Go installation method below is optional for developers.

## Getting started

All namespace, cluster, workload and tenant names below are fictional examples.
Replace them with your own environment's values before running commands.

To open the interactive workload monitor for a specific environment:

```bash
dynar -n demo-shop --cluster example-production --monitor
```

Running `dynar` without arguments uses the namespace, cluster, and monitor mode saved during setup.
The initial suggestions are the fictional values `demo-shop` and
`example-production`. Use `dynar config edit` to set your own defaults. For portability, specify your own
namespace with `-n` and, if needed, your cluster with `--cluster`. Omit
`--cluster` to query all accessible clusters for the selected namespace.
Configure your Dynatrace source and credentials first; these command-line
options do not create a Dynatrace connection automatically.

Install Go 1.25 or later:

```bash
go install github.com/fernandocpaz/dynar/cmd/dynar@latest
dynar source add prod --url https://YOUR-TENANT.apps.dynatrace.com --default
export DYNAR_PROD_TOKEN='YOUR_DYNATRACE_PLATFORM_TOKEN'
dynar -n demo-shop --cluster example-production --monitor
```

On PowerShell, use `$env:DYNAR_PROD_TOKEN = 'YOUR_DYNATRACE_PLATFORM_TOKEN'` instead of `export`.

## Updates (same workflow as tailg)

DynaR checks GitHub's latest stable release once at interactive startup, without delaying namespace log collection. When a newer stable version is published, an in-terminal prompt offers **Later** (the default) or **Update & restart**. Press `U` to install immediately, `Tab` to change the focused action, `Enter` to select, or `Esc` to continue. DynaR will verify the downloaded executable's SHA-256 digest, check the version it reports, safely replace the installed binary, and restart with the same arguments. A failed update preserves the existing executable.

```bash
dynar update --check     # preview the latest release and What’s New
dynar update             # show release highlights, install and exit
dynar whats-new          # re-open this version’s bundled notes offline
dynar -n demo-shop --no-update-check   # disable automatic startup check
```

On the first interactive launch of each version, **What's New** shows the
bundled release highlights. Press **Enter** or **Esc** to continue; run
`dynar whats-new` to revisit them. This works without an Internet connection and
does not add notes to snapshots or redirected output. The release workflow
requires a matching summary in [release history](internal/releasenotes/changes.md).

Set `DYNAR_NO_UPDATE_CHECK=1` to disable checks by default. Updates require a writable install directory. Standalone snapshots and redirected output never prompt. Development builds do not offer automatic updates. Published releases include binaries for Linux, Windows, and macOS where supported; existing source credentials/configuration are not modified.

## Terminal UI — the actual tailg picker and log viewer

Running `dynar -n demo-shop` loads recent logs for the namespace,
then opens the **real tailg workload picker**. Use Up/Down to navigate, Space
to select multiple services, and Enter to open their log streams. The viewer
is tailg's production terminal implementation, not the old DynaR prototype
grid. Logs are formatted using tailg's original Serilog, JSON, date grouping,
severity colors, exception details and wrapping.

| Key | Behavior |
| --- | --- |
| Up/Down, Space, Enter | Picker navigation, multi-select, open selected workloads |
| Type in filter bar | Search live and retained history using tailg's exact query syntax |
| F1 | Toggle matches-only / surrounding context |
| F3 | Open full ERR/FTL history for the selected pod |
| F5 | Heartbeat analysis |
| F6 | Trace correlation |
| F8 | Issue radar |
| F9 | Traffic and latency analytics / charts |
| F10 | Security radar |
| S | Security assessment for the selected log |
| Enter | Open the highlighted full log detail |
| A (in detail) | AI explanation (if configured and explicitly invoked) |
| Esc | Close current detail/diagnostic view |
| Q / Ctrl+C | Leave viewer; return to picker or exit |

The picker F action for live-only recording is being brought across as a
separate adapter feature. `--all` intentionally skips the workload picker and
opens one combined timeline. `--no-ui`, `--once --group`, and redirected
NDJSON output remain available for automation.

In interactive mode, `--search` preloads a tailg filter; `--regex --search`
uses tailg's regular-expression include mechanism. `F1` changes the
match/context display. Only logs ingested and accessible in Dynatrace can be
displayed; retention, permissions, sampling and query budgets still apply.

The token must have permission to query Grail logs, including `storage:logs:read` and applicable bucket read permissions. A Dynatrace **platform token** or OAuth2 access token works with the Platform Query API; classic `Api-Token` credentials do not. Keep tokens out of source control and command-line arguments. An alternative is OAuth client credentials, configured using `DYNAR_PROD_CLIENT_ID` and `DYNAR_PROD_CLIENT_SECRET`.

## Primary commands

```bash
dynar -n demo-shop                             # tailg workload picker → tailg live log viewer
dynar -n demo-shop --source qa --cluster example-testing
dynar -n demo-shop --since 24h --once          # historical logs once
dynar -n demo-shop --search 'timeout'          # text search across all services
dynar -n demo-shop --level ERROR --service checkout-api
dynar -n demo-shop --search 'timeout|failed' --regex
dynar -n demo-shop --once --output ndjson > logs.ndjson
dynar -n demo-shop --once --group                # snapshot grouped by service
dynar -n demo-shop --no-ui                       # legacy plain streaming mode
dynar -n demo-shop --all                         # open all services in a shared timeline

dynar source list
dynar source use qa
```

`dynar -n demo-shop` executes `fetch logs | filter k8s.namespace.name == "demo-shop"`, including log records for **every service, pod and container with that namespace attribute**. No application discovery or hardcoded service lists are needed. Default lookback: **30 minutes**. Default refresh: **10 seconds**. Override these with `--since` and `--refresh`.

## Data retrieval and reliability

- Runs read-only queries through Dynatrace Grail Query API (`query:execute` and `query:poll`).
- Starts with the newest records and adjusts subsequent time windows to the observed log rate. DynaR rechecks the timestamp at a page boundary and sorts each update chronologically. A burst that fills a page at one timestamp can still be incomplete.
- Requests up to 5,000 records per query (`--limit`). The default budget is 32 log queries per update (`--max-queries`). The viewer retains up to 100,000 records (`--buffer-lines`). Lower that setting to reduce memory use, especially with separate Windows panes. Snapshot exports can include more rows than the viewer retains.
- During live polling, overlapping reads cover the previous five minutes for late arrivals. DynaR keeps unfinished intervals in memory and retries them after reading recent logs. It reserves part of the same budget for older gaps when possible. Recovery needs at least two queries per update. Sustained overload can outpace recovery.
- The workload and pod pickers show the latest namespace read, pending ranges, backfill rows, and any buffer evictions. Counts describe a single read and can include previously seen records. Evicted rows were retrieved and have since aged out of memory. Live windows report incomplete reads, and F12 can reload a narrower interval.
- DynaR can only query logs tagged with `k8s.namespace.name` that Grail ingested, retained and made accessible to your account. Sampling, delayed ingestion, API limits and slow viewers can still leave gaps.

### Check a log window

Use `--verify-counts` to compare the retrieved rows with a separate Grail count for the same source, scope and time interval. This is optional because it adds a query and can increase scan costs. DynaR uses spare capacity within the query budget. A missing or sampled count is reported as unknown. A count difference can also reflect data arriving between queries.

```powershell
dynar -n demo-shop --cluster example-production --once --verify-counts --output ndjson --from 2026-01-20T14:00:00Z --to 2026-01-20T14:15:00Z > logs.ndjson
```

The summary and warnings go to stderr. For example, `Logs · 60000/60000 Grail · 60000 new · 25 filtered` means the count matched before 25 rows were removed by local filters. The NDJSON file contains 59,975 events. Matching totals do not prove that every individual record is identical.

A snapshot stops at the configured budget. If it reports a gap, use shorter adjacent intervals with an inclusive start and exclusive end, or increase `--max-queries`. For a burst at one timestamp, increase `--limit`. Live sessions retry budget gaps and count mismatches in the current scope. Changing scope or exiting discards the retry queue.

## Sources and credentials

`dynar source add NAME --url https://TENANT.apps.dynatrace.com` stores only the source URL in the OS user configuration directory (`dynar/config.json`). `--default` makes it the default source. `DYNAR_CONFIG` overrides the configuration file path. If no named sources are configured, `DYNAR_URL` can provide the base URL.

Per-source `DYNAR_<SOURCE>_TOKEN` and global `DYNAR_TOKEN` variables are supported. OAuth client credentials can be provided through `DYNAR_<SOURCE>_CLIENT_ID` and `DYNAR_<SOURCE>_CLIENT_SECRET` (or the global variables). Source names are uppercased with dashes replaced by underscores.

## Development

```bash
go test ./...
go vet ./...
go build -o dynar ./cmd/dynar
```

DynaR is an independent repository; tailg is unchanged.

References: [Dynatrace platform tokens](https://docs.dynatrace.com/docs/manage/identity-access-management/access-tokens-and-oauth-clients/platform-tokens) and [Grail Query API](https://developer.dynatrace.com/develop/platform-services/services/grail-service/).

## Shared UI and provider-only functionality

Interactive mode uses `github.com/fernandocpaz/tailg/pkg/logui`. DynaR shares one namespace scan across the selected workloads each polling interval, then supplies the results to tailg's UI via an in-memory multiplexer. Source and authentication remain Dynatrace; tailg remains fully usable with Kubernetes unchanged.

The exact tailg log-viewer shortcuts replace DynaR's former prototype grid shortcuts. In particular, F1 filters matches, F3 opens retained error logs, F5 shows heartbeat analysis, F8 issues, F9 analytics/charts, F10 security, and F6 traces. The workload picker uses Space multi-select and Enter open. `--all` skips the picker. Full-history searches use the selected `--since` window and fail visibly if query completeness cannot be confirmed.

Kubernetes-only picker actions (pod commands, CronJob execution, node diagnostics, ConfigMaps/Secrets, pod metrics, network inspection) are disabled in the Dynatrace provider. No `kubectl` is required. The original standalone prototype UI has been retired; tailg's shared viewer is the only interactive log implementation.

## Search and analysis parity

DynaR uses tailg's native filter/query parser for both live logs and historical
results. Type in the search bar to use expressions such as
`level:ERR service:checkout-api`, `trace:<32-char-id>` or `status:>=500`.
`dynar -n demo-shop --search "timeout"` initializes that filter. With
`--regex --search "timeout|failed"`, DynaR uses tailg's include-regex
formatter instead. `--since` controls the bounded historical lookup.

The F3 error inspector now retains stack frames split into multiple Grail
records using tailg's original exception continuation rules.

AI analysis is opt-in per selected log and uses the same provider configuration
and source-repository mapping already configured for tailg
(`TAILG_AI_*` and tailg's owner-restricted saved settings). No Dynatrace logs
are sent to an AI provider unless the operator explicitly invokes an AI action.

## F-key live log recording

In the actual tailg workload picker, highlight a service or select multiple with
Space, then press **F**. DynaR creates a timestamp-suffixed `dynar_*.ndjson`
file in the working directory and opens the shared tailg log viewer. The file
records only events timestamped **at or after the F keypress**; the initial
historical buffer is not written. Captures contain original raw messages,
workload, pod, container, timestamp, level, trace ID, and request ID, intended
for downstream AI investigation. Tailg's in-view recording path can be copied.

## Windows Terminal split panes (tailg-compatible)

```powershell
dynar -n demo-shop --split-panes
```

Pick several workloads with Space and press Enter. DynaR opens one Windows
Terminal pane per selected service in a single tab. DynaR uses the terminal dimensions at launch to place panes side by side on wide screens, stack them in narrow windows, or form balanced rows for larger selections. Each pane preserves the configured Dynatrace source,
cluster, lookback, retrieval limits, count verification and search settings, with its own tailg log viewer.

Like tailg's separate-process panes, **each DynaR pane queries Dynatrace
independently**. For high-volume namespaces, opening a single multi-service
session is more API-efficient. The split feature requires Windows Terminal
(`wt.exe`) and Windows; WSL/Linux/macOS continue using the shared in-process
log viewer.

Split panes share a single tailg filter-state file, so typing a live filter and
pressing F1 in one pane synchronizes the text query and matches-only mode to
the others. DynaR uses the same filter synchronization implementation as tailg.
The picker F action always opens a single recording session rather than
launching split panes, preserving the live-only recording cutoff.

## Tailg-style interactive update dialog

The startup update check now opens the **actual tailg modal** with DynaR branding.
Tab/arrow keys select **Later** or **Update & restart**; Enter confirms, U updates,
and Esc continues without updating. The network update check is performed only
for stable interactive builds when `--no-update-check` is not specified.
DynaR continues to use **its own** GitHub release, SHA-256 verification, and
binary replacement logic; it never downloads or installs tailg as an update.

## F9 charts from Dynatrace HTTP log attributes

DynaR now forwards Grail HTTP method, route, response code and duration fields
into tailg's F9 rolling analytics when those fields are present on *individual
log records*. DQL explicitly requests standard attributes such as
`http.request.method`, `http.response.status_code`, `url.path`,
`duration` and `duration_ms`. Durations are included only when the returned
value includes a unit or the source field explicitly identifies milliseconds.

This is an **observed HTTP-completion log chart**, not a Dynatrace APM metric
or proof of all incoming traffic. If your application does not log HTTP
completion records with method/path/status or duration, F9 will show no HTTP
samples rather than manufacture request rates or latencies.

## Dynatrace-backed workload health and resource monitoring

```bash
dynar -n demo-shop                 # open tailg workload picker; press M to monitor
dynar -n demo-shop --monitor       # start monitoring immediately
dynar -n demo-shop --cluster example-production --monitor
```

**M** toggles a 30-second Dynatrace scan. The shared tailg picker shows log
health for each workload: gray for quiet, orange for warning events, red for
errors, flashing red for >=5 recent errors and amber/unknown for incomplete
logs. Monitoring never calls kubectl. **F9** opens the actual tailg resource
charts (CPU, memory and log alerts). **R** refreshes the monitoring snapshot.

CPU is deliberately shown as **% of the configured workload CPU limit** (not
arbitrarily converted millicores); memory is shown as observed working set
in MiB, optionally compared with the configured memory limit. When CPU limits
are missing, CPU% is **—** rather than 0. No resource reading is invented
when Dynatrace metrics are absent or a query fails.

Permissions: API tokens require `storage:metrics:read` and
`storage:buckets:read` for metrics; logs still require `storage:logs:read`.
For OAuth, DynaR uses an independent metrics access token so a missing metrics
permission does **not** prevent log-only operation. CPU/memory queries use
Dynatrace's Grail `dt.kubernetes.container.*` metrics, grouped by namespace
and workload with optional `--cluster` filtering. Monitoring data is scoped
to the log workloads discovered by DynaR. Missing log coverage or a saturated
local buffer cannot yield a healthy status.

Charts are telemetry observations, not direct pod readiness probes and not
proof of Kubernetes Deployment readiness. Monitor results may lag ingestion.

## Source label in terminal UI

The **Source** label in the tailg-style workload picker and log viewer shows the
selected Kubernetes cluster, such as `example-production` or `example-testing`. If no cluster
filter is selected, the label reads **all clusters** rather than implying a
specific environment. This is display-only: `--source prod` still selects the
configured Dynatrace connection and its credentials, while `--cluster example-production`
scopes the Grail query. No stored source settings are changed.

## Multiple workloads and exact pod split panes

On **Windows Terminal**, selecting two or more workloads in the tailg-style
picker using **Space**, then pressing **Enter**, automatically opens a
separate live-log pane for each selected workload, exactly like tailg.
Press **P** in the picker to select exact Grail-discovered pods; mark two or
more with Space and press Enter to open one pane per **pod**, not a combined
log stream. The panes retain the same namespace/cluster, source profile,
lookback and synchronized F1/text filters. Each child uses an exact workload
or pod filter, so logs from unrelated pods cannot appear in its pane.

On Linux/WSL/macOS, selections still use a combined timeline (matching tailg's
Windows-only auto-split behavior). **F** live recording remains single-view;
`--split-panes` is still supported as an explicit Windows Terminal command.
Each pane currently makes an independent Grail request; very large selections
increase Dynatrace query volume.

The interactive log viewer omits the repeated pod-name column to maximize message space. Pod identities remain available in structured filters (`pod:`), diagnostics, and recorded log metadata.

## Distributed span waterfall (F6)

Highlight a log containing a trace ID and press **F6**. DynaR loads correlated
logs and requests Grail spans on demand, within 30 minutes either side of the
selected trace's retained log timestamp. Spans are queried by exact trace ID
across accessible services and namespaces, without restricting to the current
workload. The waterfall opens automatically when spans are returned.

- **Tab** switches between spans and the correlated log timeline.
- **Up/Down** and **Page Up/Down** navigate; **Space** expands/collapses children.
- **Enter** shows span metadata, including HTTP, database and messaging fields
  when captured. **L** shows logs with the selected span ID; **L** again in
  the log view restores all trace logs. **R** refreshes; **Esc** returns.
- Summary shows the observed time envelope, span/error counts and longest
  observed operation. This is not a computed causal critical path. Missing
  parents are shown separately; sampled/truncated data is marked incomplete.

The PAT requires `storage:spans:read` and `storage:buckets:read` for span
queries. OAuth uses a separate lazily requested spans token, so existing
log-only credentials continue working. If access is denied or no spans are
retained, DynaR stays on the correlated logs. The current span query is
bounded to 5,000 records per trace; absence of results does not prove no
spans exist outside the queried time window. In the waterfall, select a database span and press Enter to read its captured SQL statement. Use ↑/↓ or Page Up/Page Down to scroll. Press **C** to copy the full captured statement to the clipboard. SQL availability and masking depend on the telemetry captured for that span.
Press **H** in SQL span details to compare the selected call with the previous 24 hours of matching client spans in the same service, cluster, and namespace. The comparison uses captured SQL text, which may be partial, and reports observed call count, errors, median, p95, and maximum duration.

## Compact trace markers and clean log display

The interactive log timeline displays compact markers from validated local IDs:

- `[T]`: a trace ID is available; press F6 to investigate.
- `[TS]`: both a trace ID and span ID are available.
- `[S]`: a span ID alone; a trace ID is still required for F6.
- No marker: neither ID is available.

Markers do not confirm that Grail retained any spans. No additional network
requests are made just to render the markers.

Clean display is on by default. Routine non-severe HttpMessageHandler cleanup
cycles and handler expiry, and successful health-check completion messages,
are hidden from the normal timeline. Warnings, errors, unknown levels, and
known slow/failed HTTP requests stay visible. **F11** toggles clean/raw display
in the current viewer. Explicit searches bypass this suppression, and retained
raw logs, recordings, trace views and analytics remain unaffected. This is a
local display filter, not a reduction of Dynatrace ingestion/query volume.

## Global time filter (F12)

Press **F12** in any interactive log viewer. All DynaR log windows using the same user configuration automatically adopt the same timeframe, including separately opened Windows Terminal panes. The range is persisted independently of text filters and credentials; selecting **L** in the time menu restores the rolling default (`--since`, normally 30 minutes).

- **1–9**: rolling last 5m, 15m, 30m, 1h, 2h, 6h, 12h, 24h, or 7d. The selected window continues moving as live events arrive.
- **C**: custom date/time picker. No timestamp typing: Left/Right selects year, month, day, hour, minute or second; Up/Down changes it; Tab switches From/To. +/- changes the selected component by five, N sets the end to now, and PgUp/PgDn shifts the full range by one day. The preview shows the exact interval, duration and local UTC offsets. Invalid calendar dates, future dates and crossed endpoints are automatically corrected; Enter applies to all windows, Esc cancels.
- **F**: freeze current interval; **A**: center on the selected log (±5 minutes, clamped to now). **T/Y**: today so far / yesterday.
- **Left/Right**: move by one interval; **+/-**: zoom in/out; **R**: reload; **L**: live default. Alt+Left/Right shifts directly from the main log view.
- The time bar shows the current range, live/fixed state, loading and incomplete-result notices. Exact intervals are bounded to 31 days per request and by the existing query and buffer limits. Narrow the range if it is incomplete.

Time settings synchronize every 250 ms. A change cancels superseded local requests; no request is made for uncommitted date edits. Fixed intervals reuse complete contained snapshots and isolate historical display from incoming live records. Text search after a committed time change runs against the loaded interval instead of making repeated Grail calls; F1 toggles context vs matches. Range fetches reuse proven broker-cache coverage and query only missing recent time plus the late-ingestion overlap when possible. Otherwise they query only selected workload/pod targets and the requested timeframe. Reload bypasses the cache in all windows. Each Windows pane is still a separate process: it runs its own targeted query when needed, and existing live polling continues. No log data is shared on disk. The rolling display ages out old rows every five seconds. Recordings and live diagnostics continue receiving live events; correlated log, error, and detail history queries use the selected timeframe. Distributed span retrieval still uses its own trace-centered window, and live analytics retain their normal rolling semantics.

## Loading indicators

DynaR displays an animated activity indicator during initial namespace loading, update installation, historical time-range requests, searches, full log details, trace/span retrieval, AI analysis and monitor refreshes. Startup and command-line update waits also show elapsed time in interactive terminals. Indicators stop when operations finish or fail; no percentage is invented for queries of unknown duration. Redirected output uses a plain status line without animation. The indicators do not trigger extra Dynatrace requests.

## Switch Kubernetes cluster or namespace

From the interactive workload picker, press **C** to switch cluster or **N** to switch namespace. Type to filter, use Up/Down and Enter to select, or enter an exact name if it was not discovered. Esc cancels; Ctrl+U clears the search and Ctrl+R refreshes the selection dialog (cached results expire after two minutes). Choose **all clusters** to remove the cluster filter. The current Dynatrace source and credentials remain unchanged.

Discovery uses accessible Grail log attributes over the last 24 hours (or the selected fixed F12 interval). It is not an authoritative Kubernetes inventory: quiet or inaccessible namespaces might not be listed. Recent choices in the current DynaR session are ranked first. Each scope change cancels previous polling and starts a separate log buffer; if the new query fails the previous scope is retained. F12 selection is preserved, while the workload picker uses the normal live lookback to discover workloads. Existing independently launched Windows Terminal panes keep their original scope. Return from a log viewer to the workload picker to switch scopes.

## Per-window exclusions (E)

Drag across text within one visible log row, then press **E** (either case after a selection). The selected literal is excluded immediately and the management modal opens. With no selection, **Alt+E** opens the modal. Both uppercase and lowercase letters are available in the live filter. Use **Alt+S** to assess the selected log. Type or paste a pattern and press Enter to add it. Up/Down selects an existing pattern; Delete removes it; Esc closes the modal. The header's **E [n]** pill shows the number of active exclusions. Native terminal copy/selection is available via Shift-drag where supported by your terminal.

Exclusions are case-sensitive literal substring matches, not regular expressions. They affect the main timeline including live and F12 historical results, independently of shared search filters and clean/raw mode. Removing an exclusion restores matching retained rows. Raw recording, ingestion, trace diagnostics and analytics are unchanged. Rules are saved locally in the DynaR configuration directory, separately by Dynatrace source, cluster, namespace and exact workload/pod selection (or the combined all-workloads view). Reopening that scope restores its exclusions; rules are not globally synchronized. Two simultaneous windows targeting the same scope have independent in-memory rules and the last save wins for that scope. Avoid storing secrets as patterns.

## Open Dynatrace resource details (O)

In the interactive workload picker, highlight a workload and press **O** to open its Dynatrace entity page (including replica and resource details). Press **P** to enter the exact-pod picker, highlight a pod, and press **O** to open its Kubernetes pod resource page. DynaR remains open. Your default browser uses its normal Dynatrace sign-in and permissions; credentials are never included in the link.

The shortcut resolves real entity IDs from Grail logs within the selected cluster and namespace, using the fixed F12 interval when present or a 24-hour lookback. If an ID is absent or the selected name resolves to multiple IDs, DynaR displays an error rather than opening the wrong entity. Select a specific cluster with C or narrow the time interval when necessary. The browser's own resource timeframe and available metrics are controlled by Dynatrace. Supports Windows, macOS, Linux desktop and WSL when a browser launcher is available.

### Pod telemetry

The `P` pod picker refreshes observed pod readiness, state, restart counts, age, CPU/memory, recent log activity, image and node data independently of historical log time ranges. `R` refreshes the data. The workload READY column counts observed pods with known readiness. Smartscape requires `storage:smartscape:read`; resource metrics require `storage:metrics:read`. Unknown or ambiguous fields remain unknown. Pod selection remains limited to pods discovered through logs. Pod telemetry is best effort and depends on ingestion and permissions.

## Export an exact incident window

Use `--once --from <RFC3339> --to <RFC3339>` to fetch the same historical window
again, without calculating a rolling lookback. Include a timezone offset or
`Z` on both timestamps. The start is inclusive and the end is exclusive; windows
can be up to 30 days. Do not combine these options with `--since`.

```powershell
dynar -n demo-shop --cluster example-production --once --from 2026-01-20T14:00:00Z --to 2026-01-20T14:15:00Z --output ndjson
```

Snapshot filters such as `--level` and `--service` still apply. Warnings about
sampling or query limits go to stderr. NDJSON contains real log data from your
selected source; check it for sensitive values before sharing.

## Investigate an incident (Alt+I)

Highlight a log line, an F8 issue, or a span in the F6 waterfall and press
**Alt+I**. DynaR pins the selected workload or service, cluster, namespace,
and current F12 time range, then compares observed Dynatrace request spans
with the preceding equal-length interval. Older selected records get a
centered window when the existing range is rolling. If the scope is
ambiguous, select an exact cluster; use **F12** to choose a range of two
hours or less.

The overview shows request count, failed-request rate as flagged by
Dynatrace and p95. Pod and templated HTTP route rows highlight up to five
groups each. DynaR marks sampled, limited, or unavailable results and
suppresses p95 when fewer than 20 durations are available for the row.
These are retained request spans, not an estimate of all application
traffic. A blank window does not establish that no requests occurred.

- **Enter** opens the example trace for a row marked **\***. **Esc** returns
  to the comparison and then the original log, F8 issue or trace view.
- **D** shows up to five recorded, scope-matched Grail deployment events.
  It does not infer deployments from pod restarts. This optional view
  needs `storage:events:read` as well as applicable bucket access.
- **C** copies the source alias, cluster, namespace, service or workload,
  incident window and trace ID. It omits raw logs, SQL and credentials;
  nothing is sent to an AI provider by this action.

The comparison needs `storage:spans:read` and applicable bucket access.
It runs only when requested and does not require Kubernetes access, a
SQL Server connection or a DynaR MCP server.


### Incident bookmarks

In the **Alt+I** comparison, press **B** to save the incident. Highlight a row
with a trace marker first to save that example trace; otherwise DynaR keeps
the original trace if there is one. The screen shows the bookmark ID.

```powershell
dynar bookmark list
dynar bookmark open 0123456789ab
dynar bookmark delete 0123456789ab
```

Opening a bookmark returns directly to the comparison with the original time
window and scope, without opening a live log stream or changing the shared F12
time range. Press **T** to open the saved trace when available. The source must
still be configured and you need access to the retained Dynatrace data.

Bookmarks are stored beside your local DynaR configuration. They hold source
alias, cluster, namespace, workload/service, window, and optional trace anchor
only. They do not store logs, SQL, or credentials, and do not sync elsewhere.
