# Sentinel walkthrough

[Watch the 88-second recording](demo.mp4) · [Open the interactive tour](tour.html)

This silent recording follows a local operator through two synthetic checkout incidents. The captions below are also visible in the video.

**00:00 · Sentinel**
Five local services are handling synthetic checkout traffic.

**00:03 · Deployment**
A new checkout release goes live just as the payment provider fails.

**00:08 · Trace**
The gateway reports errors. Follow the failing request back to Payments.

**00:13 · Trace**
Inventory reaches the ledger. The payment adapter fails before it writes.

**00:19 · Investigation**
Llama 3 reads the evidence. Sentinel probes the previous checkout release.

**00:26 · Control**
All eight probes fail on the old version too. Rolling back would leave checkout broken.

**00:31 · Approval**
The proposed change routes payments to standby. Only the operator can approve it.

**00:37 · Preflight**
Sentinel checks fresh traffic before switching providers.

**00:42 · Recovery**
All 24 verification requests passed. Checkout is still on v2.4.1.

**00:49 · Postmortem**
Compare the original failed trace with the recorded recovery.

**01:01 · Second drill**
What if payments and inventory fail together?

**01:05 · Two faults**
The traces split between payment errors and inventory timeouts.

**01:10 · Escalation**
No single change addresses both failures. Sentinel stops for manual review.

**01:16 · Evaluation**
Llama 3 and the evidence checks passed 15 controlled trials across five scenarios.

**01:24 · Sentinel**
Vijaya Sunil Meka     /     Go  ·  OpenTelemetry  ·  Temporal  ·  Llama 3
