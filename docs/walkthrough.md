# Sentinel walkthrough

[Watch the 85-second recording](https://sunil-meka.github.io/sentinel/) · [Open the interactive tour](https://sunil-meka.github.io/sentinel/tour.html) · [MP4](demo.mp4) · [Offline tour](tour.html)

This silent recording follows a local operator through two synthetic checkout incidents. The captions below are also visible in the video.

**00:00 · Sentinel**
Five local services are handling synthetic checkout traffic.

**00:03 · Deployment**
A new checkout release goes live just as the payment provider fails.

**00:06 · Trace**
The gateway reports errors. Follow the failing request back to Payments.

**00:12 · Trace**
Inventory reaches the ledger. The payment adapter fails before it writes.

**00:18 · Investigation**
Llama 3 chose the previous release as its first check. All three checks ran.

**00:24 · Control**
All eight probes fail on the old version too. Rolling back would leave checkout broken.

**00:28 · Approval**
The proposed change routes payments to standby. Only the operator can approve it.

**00:30 · Experiment**
Four isolated copies test three changes and a baseline. Live traffic is untouched.

**00:33 · Result**
The rollback failed all 24 checks. Only the standby provider restored checkout.

**00:38 · Preflight**
Sentinel checks fresh traffic before switching providers.

**00:43 · Recovery**
All 24 verification requests passed. Checkout is still on v2.4.1.

**00:49 · Postmortem**
Compare the original failed trace with the recorded recovery.

**01:00 · Second drill**
What if payments and inventory fail together?

**01:04 · Two faults**
The traces split between payment errors and inventory timeouts.

**01:10 · Escalation**
No single change addresses both failures. Sentinel stops for manual review.

**01:14 · Evaluation**
Llama 3 and the evidence checks passed 15 controlled trials across five scenarios.

**01:21 · Sentinel**
Vijaya Sunil Meka     /     Go  ·  OpenTelemetry  ·  Temporal  ·  Llama 3
