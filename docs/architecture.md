# How Sentinel decides when to stop

[Run the lab](../README.md) · [Evaluation and captured experiments](evaluation.md) · [Development](development.md)

The hard case is a bad deployment and an unrelated outage that begin at the same time. A high error rate says checkout is broken. It does little to identify what to change.

## Follow a request

[The lab](../internal/lab/lab.go) starts five Go HTTP listeners on random loopback ports. A request enters Gateway, visits Checkout, reserves inventory and then requests payment. Each successful downstream call writes a synthetic event to Ledger. Ledger increments a counter and retains no customer data.

```mermaid
sequenceDiagram
  participant G as Gateway
  participant C as Checkout
  participant I as Inventory
  participant P as Payments
  participant L as Ledger
  G->>C: POST /checkout
  C->>I: POST /reserve
  I->>L: POST /reservations
  L-->>I: 204
  I-->>C: 204
  C->>P: POST /charge
  alt Primary provider unavailable
    P-->>C: 502
    C-->>G: 502
  else Standby available
    P->>L: POST /charges
    L-->>P: 204
    P-->>C: 204
    C-->>G: 204
  end
```

A broken payment adapter can leave Ledger green. Inventory still reaches it. A map drawn from service health alone would be misleading. Sentinel reconstructs each edge from actual span and parent IDs. The map marks the service that recorded the error, while failed upstream calls show its impact.

Each listener extracts and injects W3C trace context. The [in-memory OpenTelemetry exporter](../internal/lab/trace.go) synchronously gathers spans so the complete trace is ready when the gateway responds. Orphaned trace groups are capped at 128. This adds work to the measured request and is appropriate for a small teaching lab.

[The monitor](../internal/incident/monitor.go) retains the last 900 primary traces in a ring. The live service map uses a four-second window. The time chart has 60 completed seconds and the current second. The p95 is the nearest rank of the measured durations. The browser gets snapshots through server-sent events every 500 ms. Recorded trace playback slows the timeline while preserving measured span offsets and durations.

## Make the comparison meaningful

The injector changes checkout from v2.4.0 to v2.4.1 while activating a fault. Even an unrelated outage coincides with deployment. The old release remains available for control requests with its own worker pool and the same downstream configuration. The control uses a separate round-robin counter so probes cannot steer which replica the next live request will hit.

| Fault | Mechanism | Evidence needed for a proposal |
| --- | --- | --- |
| Worker leak | The new handler retains its slot in a buffered channel. After 6–8 calls the pool is full. | Checkout returns 503 with exhausted workers, the pool is full on each failure and the old release passes. |
| Payment outage | The synthetic primary adapter returns 503. Payments reports a downstream 502. | Both releases attribute failures to the primary payment route with available checkout capacity. |
| Slow inventory | Replica B takes 140–160 ms against a 65–75 ms budget. Every other reservation visits B. | Both releases show partial failure at B with 504 responses. |
| Combined failure | Requests reaching A proceed to the failing payment adapter. Requests reaching B fail at inventory first. | Multiple failure signatures require manual investigation. |

The monitor separates generations at deployment, remediation and reset. Late completions from an earlier generation can never enter a decision window. Control requests bypass the primary ring. When the lab is idle, traffic pauses about ten seconds after the last viewer or metrics reader disconnects, unless an active step needs measurements.

## Separate inference from authority

1. The engine watches 20 requests after an injected deployment. A failure rate below 20% stops the drill without a proposal.
2. The optional [Ollama client](../internal/investigate/ollama.go) sends aggregate counts, HTTP codes and worker occupancy to an installed local model. It asks which read-only tool should run first. The other two always follow.
3. [Evidence collection](../internal/investigate/evidence.go) groups failed spans by source, checks pool saturation and sends eight sequential probes through the previous release. Each sample keeps the status sequence, one trace per error signature and a passing example when available.
4. The model receives measured failure summaries and returns a category, an evidence reference and a sentence. It never receives the injector configuration, expected answer, selected intervention, executable command or user-entered text. The category and reference are checked. The prose can still be wrong, so it is displayed separately.
5. [The policy](../internal/investigate/policy.go) computes the available operation independently. It can offer a rollback, a switch to the standby provider or a replica drain. A valid model disagreement removes the operation. If inference is unavailable or malformed, a visible warning identifies the evidence-only fallback. That fallback can still propose a supported action for human review.

Model instructions describe the known fault vocabulary. This is a constrained investigator with a mandatory checklist. The model cannot write to a service, specify an address or choose execution parameters.

## Bind approval to an exact proposal

```mermaid
stateDiagram-v2
  [*] --> Detecting
  Detecting --> Investigating: error threshold met
  Detecting --> Escalated: below threshold
  Investigating --> Awaiting: one supported action
  Investigating --> Escalated: ambiguous or conflicting
  Awaiting --> Declined: operator declines
  Awaiting --> Rechecking: operator approves
  Rechecking --> Escalated: evidence changed
  Rechecking --> Applying: same operation
  Applying --> Verifying: target set
  Verifying --> Resolved: all checks pass
  Verifying --> Escalated: errors or busy slots
```

The operator's decision must match the incident ID, revision and exact proposed action. A second click or stale tab gets HTTP 409. Approval starts a new observation window. Even a request that started before approval and completed afterwards is excluded. The policy runs again over 20 new requests and eight fresh probes. If the operation changes, the engine stops.

[The executor](../internal/incident/step.go) saves the intended target before applying it. Each target is absolute. Repeating “route payments to standby” after a crash cannot toggle the adapter back. The executor requires 24 new successful requests and zero occupied workers at the end before declaring recovery.

A decline leaves the affected network running for inspection. Ending an unfinished drill archives a cancellation. Teardown is blocked while an approved operation is in progress.

## Test the other decisions

**Compare fixes** starts a separate [experiment](../internal/experiment/compare.go) on demand. The original injector settings initialize four independent networks. Each receives 20 requests to reproduce the failure, followed by either no change or one of the three available interventions. A further 24 requests measure each result. All four networks are discarded.

The experiment receives a copy of the initial conditions. It has no reference to the operator's network. Its measurements never satisfy the approval or verification steps. For reproducibility, archived reports retain the original conditions in their private local files. JSON and Markdown exports omit that configuration.

[See the comparison in the review dialog](compare.png) · [Inspect recorded results and spans](alternatives.json)

## What survives a restart

[Temporal](../internal/runner/temporal.go) runs one workflow per incident. Activities perform the I/O. Each activity has a 90-second start-to-close timeout and up to three attempts with exponential backoff. While waiting, a signal prompts the worker to read the checkpoint. A periodic reread covers a crash between committing a decision and sending the signal. Signals carry no authority to approve an operation.

Without Temporal, the [local runner](../internal/runner/runner.go) drives the same state transitions. Both runners use an atomic file checkpoint. A single process holds the state directory lock. An activity commits only if the case it started with is still current. Ending a drill cancels outstanding work and prevents a late result from replacing a newer case.

| Survives restart | Rebuilt or lost |
| --- | --- |
| Incident ID, stage, revision, tool outputs, representative traces, approval and operation receipt | Ephemeral ports, in-flight requests, rolling telemetry and current slot occupancy |
| Archived reports and original conditions | Temporary alternative networks and their on-screen measurements |
| Temporal history when its local database is retained | Browser-only predictions and open dialogs |

The checkout network is reconstructed from the saved configuration and any recorded operation. The approval and execution state survives a process crash. This is a single-host design with local storage. It does not provide multi-host failover, store real payment effects or protect against a user modifying local files.

[Restart test](../restart_test.go) · [Approval, cancellation and preflight tests](../internal/incident/state_test.go) · [Temporal retry tests](../internal/runner/temporal_test.go)
