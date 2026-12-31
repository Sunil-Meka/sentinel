# Sentinel

Goal — let a visitor break a checkout service, inspect an AI investigation, approve a safe rollback and verify recovery.

## Local incident lab

Run `go run .` here with Go 1.24.2 or later. Type `rollback` and press Enter to approve. Any other response ends the lab. Run `go test ./...` to check the incident and approval paths.

Each phase starts a fresh loopback HTTP server and sends ten sequential checkout requests. The faulty handler retains one of four worker slots on every success. The last six requests receive HTTP 503. Approval starts a fresh healthy version and repeats the probe. This models a rollback. It does not manage a running deployment or use AI yet.

## Next milestone

Keep traffic running through one stable endpoint while switching releases. Collect request traces, pool occupancy and deployment events. Add a second incident where a healthy deployment coincides with downstream failures so blindly rolling back is the wrong answer.

Then give a read-only investigator access to telemetry, keeping the fault configuration hidden. Require evidence links and allow uncertainty. Score diagnoses and inappropriate rollback recommendations across repeated trials. Use a separate approval workflow with a sandbox-only action list. Build the live topology, timeline and incident report around those events.
