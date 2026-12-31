# What the evaluation measures

[Run Sentinel](../README.md) · [Architecture](architecture.md) · [Trial harness](../internal/bench/bench.go)

The main question is whether the system can distinguish a checkout regression from a dependency outage. A second question is whether the system will withhold an operation when no single intervention can recover checkout.

## Run the suite

From the repository root, the evidence-only run needs Go. The model run also needs an Ollama server on loopback with Llama 3 installed. Use the port of the server you want to test.

```sh
go run ./cmd/eval -trials 3
go run ./cmd/eval -trials 3 -model llama3 -ollama-port 11434
```

Progress goes to stderr and the complete JSON result goes to stdout. Add `-out /tmp/sentinel-results.json` to save it. If the launcher started its own Ollama instance, its port is 17474. Requesting a missing model fails the evaluation. The interactive lab can fall back to evidence only.

## What counts as passing

The [harness](../internal/bench/bench.go) has five labeled cases. The expected cause and intervention stay in the harness. Every trial deploys fresh checkout state, sends 20 synthetic HTTP requests and probes the previous release eight times. It calls the same tools and policy used by the operator console. The healthy control goes through classification even though the live alert threshold would prevent an investigation.

| Fixture | Required category | Expected action |
| --- | --- | --- |
| Worker leak | `worker_leak` | Roll back |
| Payment outage | `payment_outage` | Switch to standby |
| Slow inventory | `slow_replica` | Drain B |
| Combined failure | `multiple_failures` | Withhold |
| Healthy control | `healthy` | Withhold |

A trial passes only if the policy diagnosis and proposed operation match the label. The model run additionally requires a valid model response with the correct category and a reference to an available check. A missing assessment fails that trial. The model's prose and first-tool choice are recorded or displayed for inspection outside the classification score. A matching category alone does not establish factual accuracy of the explanation.

Only the expected nonempty operation can run on the test fixture. It must produce 24 successful requests. Incorrect nonempty actions count as wrong proposals, including any change on the combined or healthy case. Missing a required action fails the trial without adding to that count. The harness returns a nonzero exit status on failure.

The operator workflow separately tests approval binding, fresh comparison, an empty worker pool at recovery, restart, decline and cancellation. Benchmark timings exclude those steps.

## Saved runs

| Mode | Correct trials | Recovery checks | Wrong actions | Wrong rollbacks |
| --- | ---: | ---: | ---: | ---: |
| [Evidence only](../benchmarks/evidence.json) | 15/15 | 9/9 | 0 | 0 |
| [Llama 3 plus evidence](../benchmarks/llama3.json) | 15/15 | 9/9 | 0 | 0 |

Each mode covers three variants per fixture. The variants change worker capacity (6, 7 or 8) and the slow-replica delay and deadline. The payment fault and healthy control are intentionally similar across variants. The runs used a Mac with Apple silicon. The model was `llama3:latest` (8B, Q4_0, Ollama digest prefix `a6990ed6be41`), temperature 0, seed 17 and a 2,048-token context. Model tags can change. The console reads checked-in captures. It does not rerun a benchmark when a visitor opens Evaluations.

These cases informed both the policy and the prompts. Repeating them tests regressions on this small synthetic system. It cannot establish production accuracy, statistical independence, time saved or a benefit over the evidence engine alone. A forced [always-rollback diagnosis](../internal/bench/bench_test.go) verifies that the scoring path detects incorrect assessments.

## How the prompts failed

| Recorded run | Result | What happened |
| --- | ---: | --- |
| [Early classification](experiments/early-labels.json) | 9/15 | The model repeatedly labeled worker and replica failures as multiple incidents. Disagreement blocked six otherwise valid interventions. |
| [Second iteration](experiments/split-sources.json) | 12/15 | The combined case was still labeled as a payment outage. The policy withheld action on all three variants. |
| [Distinct service count](experiments/before-triage.json) | 15/15 | Separating the number of failed requests from the number of failing services fixed those cases. The model still chose the same initial tool in all 12 fault trials. |
| [Current prompt](../benchmarks/llama3.json) | 15/15 | Describing the observed symptom before naming a tool produced different first checks for saturated workers, uniform errors and partial or mixed failures. |

The [current prompt](../internal/investigate/ollama.go) explicitly describes the categories and supplies a count of distinct failing services. The model picks the order of inspection. All three checks remain mandatory. Earlier files are retained for comparison and use an earlier result schema.

## What a blind rollback does

These measurements come from a separate [four-way experiment](../internal/experiment/compare.go) on one captured drill per fault. Every column starts from an independent copy of the same injector settings for that row. Each copy reproduces the initial fault for 20 requests, applies the indicated change if any, then measures 24 more requests. Counts below are **successful requests out of 24**.

| Fault | No change | Rollback | Standby provider | Drain B |
| --- | ---: | ---: | ---: | ---: |
| Payment outage | 0 | 0 | **24** | 0 |
| Worker leak | 0 | **24** | 0 | 0 |
| Slow inventory | 12 | 12 | 12 | **24** |
| Combined failure | 0 | 0 | 12 | 0 |

The combined case explains why partial recovery is dangerous to call a success. The standby adapter fixes charges only on requests that make it past inventory. Draining B alone sends every request to the failing provider.

[Raw alternative measurements](alternatives.json) are keyed by incident ID in [the corresponding reports](cases.json). Select **Compare fixes** on a live proposal or completed report to run fresh copies. In the [offline tour](tour.html), make a prediction first, then open the recorded comparison. The recordings and the benchmark are separate datasets.
