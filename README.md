# Sentinel

**Checkout breaks seconds after a deploy. Would you roll it back?**

Sentinel is a local incident response lab for practicing on-call decisions. Break a five-service checkout system with synthetic traffic, replay a failed request and challenge a local AI investigator’s diagnosis. You decide whether the proposed change runs.

[**Try the interactive lab**](https://sunil-meka.github.io/sentinel/tour.html) · [Watch the 85-second demo](https://sunil-meka.github.io/sentinel/) · [Download the offline kit](https://github.com/Sunil-Meka/sentinel/releases/latest/download/Sentinel-demo.zip) · [Read the transcript](docs/walkthrough.md)

<a href="https://sunil-meka.github.io/sentinel/" aria-label="Watch the 85-second Sentinel walkthrough">
<picture>
  <source media="(prefers-reduced-motion: no-preference)" srcset="docs/preview.webp">
  <img src="docs/incident.png" width="100%" alt="Sentinel traces a payment failure through checkout, tests four alternatives, and verifies recovery on standby.">
</picture>
</a>

In this drill, **20 of 20** requests failed on the new checkout release. The previous version failed **8 of 8** probes against the same payment provider. After the operator switched to standby, **24 of 24** requests passed. Checkout stayed on the new release. [Read the incident report](docs/payment-report.md).

## When to use it

- **Practice on-call decisions.** Start a **Mystery incident**. Give yourself five minutes to identify the failing service, choose an intervention and name one observation that would change your mind. Compare your answer with the investigation.
- **Run a team drill.** Give a teammate the offline tour. Ask them to explain why two incidents with the same error rate need different responses. Use **Compare fixes** to see how many requests each alternative restores.
- **Test changes to the investigator.** When changing a prompt, local model or policy, [rerun the evaluation](docs/evaluation.md). Check which cases changed, including whether the investigator now recommends an unnecessary rollback.

Sentinel only observes the five services it starts. The [project roadmap](docs/roadmap.md) describes a future mode for continuous monitoring, incident triage and reviewed repairs in your own applications.

## Try it

**In your browser**, [open the recorded lab](https://sunil-meka.github.io/sentinel/tour.html). Scrub through traces from four drills, predict the intervention and reveal the outcome. No account or installation is needed.

**Offline**, save [tour.html](https://github.com/Sunil-Meka/sentinel/releases/latest/download/tour.html) and open it in a browser. The file contains the recordings, fonts and code. The [offline kit](https://github.com/Sunil-Meka/sentinel/releases/latest/download/Sentinel-demo.zip) also includes the [MP4](docs/demo.mp4) and transcript.

**For the live lab**, use macOS or Linux with Bash, Go [1.27.5](go.mod) and Node.js 24 with npm. The first build fetches dependencies.

```sh
git clone https://github.com/Sunil-Meka/sentinel.git
cd sentinel
./start
```

Open [127.0.0.1:7474](http://127.0.0.1:7474). On macOS, double-clicking `Sentinel.command` starts the lab and opens the browser. Stop it with Ctrl+C or `./stop`.

1. Choose **Payment outage** and click **Trigger incident**. Open a failed request to find the first service that reported the error.
2. Select **Inspect evidence**. Compare the two release samples, then open **Review change → Compare fixes**. Test three interventions on disposable copies of checkout before you approve or decline.
3. Open **View incident report** and replay the request. Export Markdown for a postmortem or JSON for the underlying evidence.
4. Start a **New drill**. Try **Worker leak** to see when a rollback makes sense, or **Mystery incident** to make the call yourself.

`./start` detects a local Temporal CLI and an installed Ollama model (default `llama3`). Both are optional. The console identifies the workflow runner and investigator in use. Without either dependency you still get live traffic, deterministic evidence checks, durable checkpoints and manual approval. No API key is needed.

## What the traces show

These are [recorded outcomes](docs/cases.json). Each row is one incident. The lab varies worker capacity and timing across runs.

| Incident | Failed on v2.4.1 | Failed on v2.4.0 | What the operator sees |
| --- | ---: | ---: | --- |
| Payment outage | 20/20 | 8/8 | Both versions hit a failing provider. Switch to standby. |
| Worker leak | 13/20 | 0/8 | Only the new release retains worker slots. Roll back checkout. |
| Slow inventory | 10/20 | 4/8 | Replica B times out on both versions. Route reservations to A. |
| Combined failure | 20/20 | 8/8 | Two different services fail. Escalate without a change. |

The first and last rows have **identical failure rates**. The failed spans distinguish a single outage from two independent failures. In the combined drill, switching providers restored just 12 of 24 requests. The other 12 still hit a slow inventory replica.

[Inspect the four-way comparison](docs/compare.png) · [Check the underlying requests](docs/alternatives.json)

## How it works

```mermaid
flowchart LR
  subgraph Lab[Five local HTTP services]
    G[Gateway] --> C[Checkout]
    C --> I[Inventory]
    C --> P[Payments]
    I --> L[Ledger]
    P --> L
  end
  Lab -->|OpenTelemetry| T[Trace samples]
  T --> E[Evidence checks]
  T --> M[Local Llama 3]
  M -->|optional assessment| E
  E -->|one supported change| W[Approval gate]
  E -->|conflict| H[Manual review]
  W -->|approved| R[Repeat comparison]
  R -->|same action| A[Apply and verify]
```

- **Go and OpenTelemetry.** Five loopback HTTP servers in one process propagate trace context. The React console draws service links from parent span IDs. An upstream error and its source look different on the map.
- **Investigation.** The model chooses the first read-only tool, then classifies the evidence and cites a check. All three checks run. A separate Go policy determines which operation, if any, the operator can approve. A valid conflicting diagnosis blocks the change. Unavailable or invalid inference is labeled as evidence-only.
- **Recovery.** A Temporal workflow or local runner checkpoints each step. Approval binds the incident, revision and exact action. Fresh samples must support the same action before it runs. Recovery requires 24 successful requests and a clear worker pool.

[Architecture, restart behavior and limits](docs/architecture.md) · [Configuration and development](docs/development.md) · [Healthy console](docs/console.png)

## Measured results

[Automated checks](https://github.com/Sunil-Meka/sentinel/actions/workflows/verify.yml) · [Evaluation methodology](docs/evaluation.md)

| Checked-in run | Passed | Verified recoveries | Incorrect rollback proposals |
| --- | ---: | ---: | ---: |
| [Evidence only](benchmarks/evidence.json) | 15/15 | 9/9 | 0 |
| [Llama 3 and evidence](benchmarks/llama3.json) | 15/15 | 9/9 | 0 |

Each run covers the four drills and a healthy control, three times each. These are regression checks on known synthetic cases. They do not estimate accuracy on unseen incidents. [How the scoring works and where earlier prompts failed](docs/evaluation.md).

Sentinel is a single-operator teaching sandbox. The traffic, payments, ledger writes and deployment targets are synthetic. Keep the console on localhost.

## License

[MIT](LICENSE)
