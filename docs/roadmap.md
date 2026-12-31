# From the lab to an on-call engineer

**Project mode is a proposal.** Today Sentinel runs a [local checkout lab](../README.md) and replays four [recorded incidents](https://sunil-meka.github.io/sentinel/tour.html). It cannot watch a repository or repair a deployment.

The goal is to clone Sentinel, point it at a project you own, and keep it on call around the clock. A developer should be able to open a single incident and see what broke, which requests were affected, what changed recently, and whether a candidate fix worked.

## What that would look like

Imagine shipping a change at 11 PM. Checkout starts returning 502s. Sentinel groups the failures into one incident, links the deploy, and checks whether the old release is failing too. In the [recorded example](payment-report.md), both versions fail on the same payment provider. Reverting the deploy would leave checkout broken.

In project mode, Sentinel would use only the sources and checks configured for that project. If it can reproduce a regression, it should propose a tested patch. If an upstream provider fails, it should identify the affected dependency and surface an approved runbook. If the evidence is incomplete, it should say what is missing and ask for help.

## Delivery sequence

1. **Connect a project.** Start from a local path. Inspect manifests, service definitions and build configuration without running repository code. Show the proposed service map, unrecognized components and missing signals. Let the owner review what Sentinel may read and retain. Use adapters so new stacks do not require a new investigator.
2. **Watch continuously.** Accept explicitly configured health checks, deployment events and OpenTelemetry traces. Group related failures, retain an incident timeline across restarts and distinguish an application outage from a missing signal. Show the last successful observation for every source. A 24/7 installation needs an always-on host and a separate heartbeat check for Sentinel itself.
3. **Triage with evidence.** Connect a failing request to a service, release and code change where available. Cite the trace and revision behind each hypothesis. Compare against a healthy sample. Offer a next diagnostic step when there is no safe control.
4. **Propose a repair.** Reproduce the failure in an isolated copy. Add a regression test that fails before the change and passes afterwards. Present a small diff, test results, remaining uncertainty and a rollback plan for review. Opening a pull request requires separate permission.
5. **Verify recovery.** Keep deployment and runtime changes behind explicit project policy and operator approval. Recheck the exact revision, target and evidence before executing a permitted operation. Measure fresh traffic, stop on partial recovery, and preserve a replayable report.

## Model and permission boundaries

For high-impact triage and repair, the recommended starting point is a frontier model evaluated on representative incidents from the target stack. Compare it with a deterministic baseline and a local model on unseen cases. Track incorrect interventions, unsupported claims, missed escalations, latency and cost. The [current lab evaluation](evaluation.md) measures known synthetic cases only.

Keep basic monitoring available when the model is offline. A remote model should receive only reviewed, redacted evidence with project-owner consent. Treat repository contents and logs as untrusted input. Keep credentials outside model context, restrict tools independently of the model, and require fresh approval when the proposed action or target changes.

## First milestone

Connect a separate sample application with no checkout-specific logic. Stop one dependency, restart Sentinel during the incident, then restore the dependency. A passing result is one deduplicated incident with a relevant trace, an explicit coverage report, a recovery timestamp and no writes to the application. Repeat with telemetry disconnected and verify that Sentinel reports the loss of visibility.
