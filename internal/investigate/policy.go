package investigate

import (
	"context"
	"fmt"
	"slices"

	"sentinel/internal/lab"
)

type Cause string

const (
	Leak     Cause = "worker_leak"
	Acquirer Cause = "payment_outage"
	Replica  Cause = "slow_replica"
	Multiple Cause = "multiple_failures"
	Clear    Cause = "healthy"
	Unknown  Cause = "inconclusive"
)

type Finding struct {
	Cause     Cause      `json:"cause"`
	Title     string     `json:"title"`
	Summary   string     `json:"summary"`
	Action    lab.Action `json:"action,omitempty"`
	Operation string     `json:"operation,omitempty"`
	Risk      string     `json:"risk,omitempty"`
	Answer    *Answer    `json:"answer,omitempty"`
	FollowUp  string     `json:"followUp,omitempty"`
	Block     string     `json:"block,omitempty"`
}

func signature(s Signal) Cause {
	switch {
	case s.Service == "checkout" && s.Error == "workers_exhausted" && s.Code == 503:
		return Leak
	case s.Service == "payments" && s.Error == "acquirer_unavailable" && s.Target == "primary" && s.Code == 502:
		return Acquirer
	case s.Service == "inventory" && s.Error == "reservation_deadline" && s.Target == "replica-b" && s.Code == 504:
		return Replica
	default:
		return Unknown
	}
}

func single(w Window) Cause {
	if len(w.Signals) == 0 && w.Failed == 0 {
		return Clear
	}
	if len(w.Signals) > 1 {
		return Multiple
	}
	if len(w.Signals) != 1 || w.Signals[0].Count != w.Failed || w.Failed < 2 {
		return Unknown
	}
	return signature(w.Signals[0])
}

// Policy is also called immediately before execution with two fresh samples.
// The model cannot set an operation, a URL, or any execution parameters.
func Policy(live, control Window) Finding {
	unknown := Finding{Cause: Unknown, Title: "Insufficient evidence", Summary: "The samples do not isolate one supported cause. Investigate manually before making a change."}
	if live.Total < CurrentSize || control.Total < ControlSize || control.Version != lab.Stable {
		return unknown
	}
	if live.Failed == 0 && control.Failed == 0 {
		return Finding{Cause: Clear, Title: "No failure reproduced", Summary: "Both release samples passed. No change is justified."}
	}
	if live.Version != lab.Candidate || live.Rate() < 20 {
		return unknown
	}
	a, b := single(live), single(control)
	switch {
	case a == Multiple || b == Multiple:
		return Finding{
			Cause: Multiple, Title: "Two independent failure paths",
			Summary:  "The evidence spans more than one failure signature. A single change could mask an unresolved outage. Escalate for manual investigation.",
			FollowUp: "Separate the payment and inventory traces. Validate each dependency independently before attempting a staged recovery.",
		}
	case a == Leak && b == Clear && live.Full == live.Failed && live.Limit > 0 && live.Occupied == live.Limit:
		return Finding{
			Cause: Leak, Title: "Checkout workers exhausted",
			Summary: fmt.Sprintf("All %d failed requests hit a full checkout pool. The previous release passed all %d probes with the same dependencies. The evidence points to a worker leak in %s.", live.Failed, control.Total, live.Version),
			Action:  lab.Rollback, Operation: "Roll back checkout to " + lab.Stable,
			Risk:     "Replaces the checkout worker pool and removes the latest release. Downstream routes stay unchanged.",
			FollowUp: "Add a release test that runs more requests than the worker limit and checks that each response returns its slot, including on error paths.",
		}
	case a == Acquirer && b == Acquirer && live.Full == 0:
		return Finding{
			Cause: Acquirer, Title: "Payment provider unavailable",
			Summary: "The primary payment route failed on both releases. Rolling back checkout would leave the same provider in the request path.",
			Action:  lab.Failover, Operation: "Switch payments to standby",
			Risk:     "Sends subsequent sandbox charges through the standby adapter. Checkout stays on " + lab.Candidate + ".",
			FollowUp: "Monitor each payment adapter separately. Before restoring the primary, verify its health and test that retried charges cannot create duplicates.",
		}
	case a == Replica && b == Replica && live.Failed < live.Total && control.Failed < control.Total && live.Full == 0:
		return Finding{
			Cause: Replica, Title: "Inventory replica B timed out",
			Summary: "Only reservations on replica B exceeded the deadline. The previous checkout release hit the same timeout. Replica A continued to respond.",
			Action:  lab.Drain, Operation: "Drain inventory replica B",
			Risk:     "Routes all reservations to replica A. This removes redundancy until replica B is restored.",
			FollowUp: "Track reservation latency by replica. Test B under the full request budget before gradually returning traffic to it.",
		}
	}
	return unknown
}

type Answer struct {
	Cause     Cause  `json:"cause"`
	Reference Tool   `json:"reference"`
	Summary   string `json:"summary"`
}

// Analyst's only outputs are a tool choice and a cited assessment.
type Analyst interface {
	Name() string
	Choose(context.Context, Window) (Tool, error)
	Assess(context.Context, Case) (Answer, error)
}

func (c *Case) Plan(ctx context.Context, model Analyst) {
	c.First = TraceFailures
	if model == nil {
		return
	}
	c.Model = model.Name()
	choice, err := model.Choose(ctx, c.Live)
	if err != nil || !slices.Contains([]Tool{CheckWorkers, TraceFailures, CompareRelease}, choice) {
		c.Warning = "The model could not select a tool. The evidence engine completed the investigation."
		return
	}
	c.First = choice
}

func (c *Case) Conclude(ctx context.Context, model Analyst) Finding {
	f := Policy(c.Live, c.Control)
	if model == nil || c.Warning != "" {
		return f
	}
	answer, err := model.Assess(ctx, *c)
	if err != nil || answer.Reference == CheckWorkers && c.Live.Full == 0 || !slices.ContainsFunc(c.Evidence, func(e Evidence) bool { return e.Tool == answer.Reference }) {
		c.Warning = "No valid model assessment arrived. This finding uses measured evidence only."
		return f
	}
	f.Answer = &answer
	if f.Action != "" && answer.Cause != f.Cause {
		f.Action = ""
		f.Operation = ""
		f.Risk = ""
		f.Block = "The model and the independent evidence checks disagree. Automatic changes are blocked."
	}
	return f
}
