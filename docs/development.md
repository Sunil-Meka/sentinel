# Running and testing Sentinel

[Overview](../README.md) · [Evaluation](evaluation.md) · [Architecture](architecture.md)

## Choose a runtime

Use macOS or Linux with Bash, Go 1.27.5 (or an installation that can fetch that toolchain), Node.js 24 and npm. The launcher also accepts Node 20.19+ on the 20 line or 22.12+ on the 22 line. The first build may download Go modules and npm packages. Run the commands below from the repository root.

| Command | What starts |
| --- | --- |
| `./start` | Builds the console, starts the Go application and detects optional local integrations. |
| `SENTINEL_MODE=light ./start` | Runs the same HTTP lab with the local workflow runner and evidence-only analysis. |
| `SENTINEL_MODE=build ./start` | Builds the embedded binary at `.sentinel/bin/sentinel` and exits. |
| `.sentinel/bin/sentinel` | Runs a previously built binary with the local runner and no model. |

Open [the console](http://127.0.0.1:7474). On macOS, `Sentinel.command` reuses an existing console or starts it and opens the browser. Use Ctrl+C in the launch terminal or run `./stop` in the same directory. When using a custom `SENTINEL_DATA`, use the same value for both scripts. The launcher shuts down only the development services it started.

The build compiles the React and TypeScript console with Vite into `web/static/app`. Go embeds those files and the evaluation captures. Run `./start` again to pick up changes to compiled files. During UI development you can keep the Go backend running and use `npm --prefix web run dev` in another terminal. The development server proxies API calls to the configured local console.

### Optional Temporal and Ollama

If the `temporal` CLI is on PATH, the default launcher starts a private development server on 127.0.0.1:17473 with a SQLite file in the data directory. To use a dedicated existing development server instead, set `SENTINEL_TEMPORAL_PORT`. Use a separate Temporal server for each independent lab. The worker queue and namespace are shared within one server.

For model-assisted investigations, install Ollama and make a local Llama 3 model available. For example, `ollama pull llama3` is a separate, optional multi-gigabyte download. The launcher never pulls a model. It looks for a running server at 127.0.0.1:11434. With the default local model layout and an installed CLI it can start a private server on 17474 instead. A locally installed model must support structured JSON output.

```sh
# Point at existing, dedicated local servers.
SENTINEL_TEMPORAL_PORT=7233 SENTINEL_OLLAMA_PORT=11434 SENTINEL_MODEL=llama3 ./start

# Use an independent scratch directory and another console port.
SENTINEL_DATA=.sentinel/scratch SENTINEL_PORT=7475 SENTINEL_MODE=light ./start
```

The defaults are `SENTINEL_PORT=7474`, `SENTINEL_DATA=.sentinel`, `SENTINEL_MODEL=llama3` and `SENTINEL_MODE=auto`. The application prints the actual runner and investigator on startup. The first inference can include model loading time. If a configured model disappears during a drill, the evidence-only fallback is identified on screen. A connection error for an explicitly selected Temporal server stops startup so a broken configuration is visible.

### State and isolation

- The data directory holds the binary, optional service logs and database, and `state/active.json`. The active checkpoint and the archived `state/INC-*.json` records include private injector settings. Use the console's report downloads to share the public evidence.
- A new drill archives the previous result when the operator resets it. History lists the most recent 100 results. Archive files stay on disk. For a clean lab, stop the current one and start with a new data directory. Keep the original directory to resume a case.
- The server accepts local hosts only. The console sends same-origin JSON with a dedicated header and binds decisions to a specific incident, revision and action. This is a trusted, single-operator local application with no user authentication. Do not expose or tunnel it to a shared network.
- No cloud inference key, container runtime, hosted tracing service or payment account is needed. All checkout endpoints are internal loopback listeners. The binary's `-h` flag lists its runtime options.

## Inspect the running lab

| Endpoint | Purpose |
| --- | --- |
| `GET /api/status` | Runner, available model, active incident and live measurements |
| `GET /api/live` | Server-sent events for metadata, case transitions and measurements |
| `GET /api/traces/{id}` | A request still in the ring buffer |
| `GET /api/history` | Completed cases, most recent first |
| `GET /api/reports/{id}?format=md` | Download a postmortem. Use `format=json` for structured evidence. |
| `GET /api/evaluations` | Saved regression results, independent of the current drill |
| `GET /metrics` | Four-second service call counts and p95 latency in Prometheus text format |

Opening the console or reading status or metrics renews the short traffic lease. The first response from an idle lab can be empty. Use the console to trigger a drill, compare alternatives or review a decision.

## Verify the build

```sh
SENTINEL_MODE=build ./start
go mod verify
go vet -tags=integration ./...
go test -race ./...
npm --prefix web run check
npm --prefix web run tour
(cd web && npx playwright install chromium && npm run e2e)
```

If Chrome is already installed, use `CHROME_CHANNEL=chrome npm --prefix web run e2e` for the last step. Playwright starts a separate evidence-only process on port 17649 with scratch state. Tests cover trace replay, operator decisions, alternative networks, narrow screens, keyboard navigation, automated accessibility checks and offline playback.

The [CI workflow](../.github/workflows/verify.yml) runs the portable checks on Linux. It uses the Temporal SDK test environment and a simulated Ollama HTTP interface. It does not need model weights or external service credentials.

### Prove the approval gate survives a crash

With a built console and a local `temporal` executable, run the opt-in integration test.

```sh
go test -tags=integration -run '^TestTemporalSurvivesProcessDeath$' -count=1 -v .
```

[The test](../restart_test.go) starts a private Temporal development server and an application on ephemeral ports with temporary state. It kills its own application process at the approval gate, restarts it and checks the original workflow run ID. It then approves once, retries the stale approval, expects a conflict and verifies 24 successful requests. This test uses the evidence engine so the durability check is independent of model availability.

### Rebuild the offline tour

`npm --prefix web run tour` uses [four exported cases](cases.json) and the corresponding [alternative measurements](alternatives.json). The script inlines the UI, fonts, icon and licenses and writes [tour.html](tour.html). It never reads the operator's live state. Open it as a local file. The offline browser test checks that no HTTP requests occur.

### Troubleshooting

| Symptom | Check |
| --- | --- |
| Port already in use | Open the existing console or set a free `SENTINEL_PORT` and a separate data directory. |
| Cannot lock the lab directory | Another process owns that state. Stop it before reopening the same directory. |
| Console says “Evidence only” | Check `ollama list`, the model tag and the selected local port. Restart after installing a model. |
| Console says “Local” | Check `temporal --version` and the data directory's `temporal.log`. Light mode always uses the local runner. |
| A trace expired | Pick a newer request or open the saved example in the incident report. |
| UI looks stale after building | Restart the binary. The production assets are embedded at compile time. |
