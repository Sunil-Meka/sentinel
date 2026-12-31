import { Experiment } from "./Alternatives"
import { Playback, Recording } from "./Playback"
import { useEffect, useRef, useState, type ReactNode } from "react"
import {
  Activity,
  Archive,
  Bot,
  ChartNoAxesColumn,
  Check,
  ChevronRight,
  CircleCheck,
  CircleX,
  Clock3,
  Download,
  FileJson,
  GitBranch,
  GitCommitHorizontal,
  LockKeyhole,
  Network as NetworkIcon,
  ShieldCheck,
  TriangleAlert,
  X,
} from "lucide-react"
import type { Meta, Metrics, Run, Sample, Service, Trace } from "./domain"
import { clock, duration, fmtMS, human, modelName, names, pct, shortDate, stages, toolNames } from "./domain"

export function Dialog({
  title,
  close,
  children,
  wide = false,
}: {
  title: string
  close: () => void
  children: ReactNode
  wide?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const element = ref.current!
    element.showModal()
    const saved = document.body.style.overflow
    document.body.style.overflow = "hidden"
    return () => {
      element.close()
      document.body.style.overflow = saved
    }
  }, [])
  return (
    <dialog
      ref={ref}
      className={wide ? "wide" : ""}
      aria-labelledby="modal-title"
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <div className="dialog-inner">
        <header>
          <h2 id="modal-title">{title}</h2>
          <button aria-label="Close" className="icon" onClick={close}>
            <X />
          </button>
        </header>
        <div className="dialog-body">{children}</div>
      </div>
    </dialog>
  )
}

export function TraceView({ t, replay = false }: { t: Trace; replay?: boolean }) {
  return (
    <div className="trace-view">
      <div className="trace-stats">
        <span className={t.code >= 500 ? "red" : "green"}>HTTP {t.code}</span>
        <span>
          {t.version}
          {t.control ? " · control" : ""}
        </span>
        <span>{fmtMS(t.ms)}</span>
        <span>{clock(t.at, true)} UTC</span>
      </div>
      <div className="trace-id">{t.id}</div>
      {replay && <Playback t={t} />}
      <div className="waterfall">
        {t.spans.map((s) => (
          <div key={s.id} className={"span-row " + (s.error ? "cause" : "")}>
            <span className="span-label">
              <b>{names[s.service]}</b>
              <small>{s.operation.split(" ")[1]}</small>
            </span>
            <div className="span-track">
              <i
                className={s.error ? "bad" : s.code >= 500 ? "affected" : "good"}
                style={{
                  left: (100 * s.offset) / t.ms + "%",
                  width: Math.max(0.9, (100 * s.ms) / t.ms) + "%",
                }}
              />
            </div>
            <span className="span-duration">{s.ms.toFixed(1)} ms</span>
            <span className={s.code >= 500 ? "red" : "green"}>{s.code}</span>
            {(s.target || s.error) && (
              <small className="span-more">{[s.target, s.error].filter(Boolean).join(" · ")}</small>
            )}
          </div>
        ))}
      </div>
      <small>
        Checkout had {t.occupied} of {t.limit} worker slots occupied as the request finished. Bar lengths show
        elapsed time within this trace.
      </small>
    </div>
  )
}

export function SampleView({ label, s }: { label: string; s: Sample }) {
  return (
    <section className="sample">
      <h4>
        {label}
        <span>{s.version}</span>
      </h4>
      <div className="sample-values">
        <span>
          <b>
            {s.failed} / {s.total}
          </b>{" "}
          failed requests
        </span>
        <span>
          p95 <b>{fmtMS(s.p95)}</b>
        </span>
      </div>
      {s.examples?.map((t) => (
        <details key={t.id}>
          <summary>
            <GitBranch size={14} />
            <span className={t.code >= 500 ? "red" : "green"}>HTTP {t.code}</span>
            <span>{t.id.slice(0, 8)}</span> <span>{fmtMS(t.ms)}</span>
            <ChevronRight size={15} />
          </summary>
          <TraceView t={t} />
        </details>
      ))}
    </section>
  )
}
export function EvidenceView({ r, blind = false }: { r: Run; blind?: boolean }) {
  const c = r.case,
    f = blind ? undefined : r.finding
  return (
    <>
      {f && (
        <div className="explanation">
          <h3>{f.title}</h3>
          <p>{f.summary}</p>
          {f.block && <p className="warning">{f.block}</p>}
        </div>
      )}
      {f?.answer && (
        <div className="model-note">
          <h4>
            <Bot size={18} />
            {modelName(c.model || "")} assessment
          </h4>
          <p>{f.answer.summary}</p>
          <small>
            {human(f.answer.cause)} ·{" "}
            <button
              className="cite"
              onClick={() => document.getElementById("tool-" + f.answer!.reference)?.focus()}
            >
              Cites {toolNames[f.answer.reference].toLowerCase()}
            </button>
          </small>
        </div>
      )}
      {c.warning && <p className="warning">{c.warning}</p>}
      {c.evidence?.map((e) => (
        <div key={e.tool} tabIndex={-1} id={"tool-" + e.tool} className="tool">
          <span>
            <Check size={14} />
          </span>
          <div>
            <b>{e.title}</b>
            <p>{e.detail}</p>
          </div>
        </div>
      ))}
      {c.live.total > 0 && <SampleView s={c.live} label="Live sample" />}
      {c.control.total > 0 && <SampleView s={c.control} label="Previous release" />}
      {!blind && r.verification && <SampleView s={r.verification} label="Verification" />}
    </>
  )
}

function CompareFixes({ r }: { r: Run }) {
  return <Experiment key={r.id} id={r.id} detail={(s, title) => <SampleView s={s} label={title} />} />
}

export function Review({
  r,
  busy,
  decide,
}: {
  r: Run
  busy: boolean
  decide: (choice: "approve" | "decline") => void
}) {
  return (
    <>
      <p className="sub">{r.id} · Local checkout sandbox</p>
      <div className="explanation">
        <h3>{r.finding?.operation}</h3>
        <p>{r.finding?.summary}</p>
      </div>
      <div className="callout amber">
        <TriangleAlert size={19} />
        <span>{r.finding?.risk}</span>
      </div>
      <div className="callout green">
        <ShieldCheck size={19} />
        <span>
          Sentinel will recheck the live and previous releases first. If the evidence changes, the operation
          stops.
        </span>
      </div>
      <CompareFixes r={r} />
      <footer>
        <button className="secondary" disabled={busy} onClick={() => decide("decline")}>
          Decline
        </button>
        <button className="primary" disabled={busy} onClick={() => decide("approve")}>
          <Check size={16} />
          Approve change
        </button>
      </footer>
    </>
  )
}

export function Timeline({ r }: { r: Run }) {
  return (
    <ol className="timeline">
      {r.events.map((ev, i) => (
        <li key={i}>
          <time>{clock(ev.at, true)}</time>
          <i />
          <div>
            <b>{ev.title}</b>
            <p>{ev.detail}</p>
          </div>
        </li>
      ))}
    </ol>
  )
}

export function Report({ r }: { r: Run }) {
  const [tab, setTab] = useState<"findings" | "timeline" | "replay">("findings")
  return (
    <>
      <div className="trace-stats">
        <span className={r.stage === "resolved" ? "green" : "amber"}>{stages[r.stage]}</span>
        <span>
          {shortDate(r.started)} · {clock(r.started)} UTC
        </span>
        {r.finished && <span>{duration(r.started, r.finished)}</span>}
      </div>
      <div className="download-row">
        <a className="secondary" href={"/api/reports/" + r.id + "?format=md"} download>
          <Download size={15} />
          Markdown
        </a>
        <a className="secondary" href={"/api/reports/" + r.id + "?format=json"} download>
          <FileJson size={15} />
          JSON
        </a>
      </div>
      <div className="tabs">
        <button aria-pressed={tab === "findings"} onClick={() => setTab("findings")}>
          Findings
        </button>
        <button aria-pressed={tab === "replay"} onClick={() => setTab("replay")}>
          Trace replay
        </button>
        <button aria-pressed={tab === "timeline"} onClick={() => setTab("timeline")}>
          Timeline
        </button>
      </div>
      {tab === "findings" ? (
        <>
          <div className={"callout " + (r.stage === "resolved" ? "green" : "amber")}>
            <ShieldCheck size={19} />
            <span>
              {r.applied ? r.finding?.operation + ". " : ""}
              {r.events.at(-1)?.detail}
            </span>
          </div>
          {r.finding && r.stage !== "canceled" && <CompareFixes r={r} />}
          <EvidenceView r={r} />
          {r.finding?.followUp && (
            <section className="sample">
              <h4>Suggested follow-up</h4>
              <p>{r.finding.followUp}</p>
            </section>
          )}
        </>
      ) : tab === "replay" ? (
        <Recording r={r} />
      ) : (
        <Timeline r={r} />
      )}
    </>
  )
}

const descriptions: Record<Service, string> = {
  gateway:
    "Accepts checkout requests and forwards each one to the active release. A downstream failure can surface here.",
  checkout:
    "Borrows a worker slot, reserves inventory, then requests payment. A separate control pool runs the previous release.",
  inventory:
    "Routes reservations between replicas A and B. Each reservation must finish within an enforced deadline.",
  payments: "Calls the active payment adapter and records a charge when the adapter succeeds.",
  ledger:
    "Counts reservation and charge writes in memory. A successful checkout normally reaches the ledger twice.",
}
export function ServiceView({
  service,
  m,
  trace,
}: {
  service: Service
  m: Metrics
  trace: (id: string) => void
}) {
  const s = m.services[service]
  return (
    <>
      <div className="explanation">
        <h3>
          {names[service]} {service === "checkout" && m.version}
        </h3>
        <p>{descriptions[service]}</p>
      </div>
      {s ? (
        <>
          <div className="trace-stats">
            <span>{s.count} calls</span>
            <span className={s.failed ? "red" : "green"}>{pct(s.failed, s.count)} errors</span>
            <span>p95 {fmtMS(s.p95)}</span>
          </div>
          <p>Measurements cover the last four seconds since the latest deployment or route change.</p>
          {service === "checkout" && (
            <div className="slots" aria-label="Worker slots">
              {Array.from({ length: m.limit }, (_, i) => (
                <i key={i} className={i < m.occupied ? "full" : ""} />
              ))}
              <span>
                {m.occupied} / {m.limit} busy
              </span>
            </div>
          )}
          {s.traceId && (
            <button className="secondary" onClick={() => trace(s.traceId!)}>
              <GitCommitHorizontal size={18} />
              Inspect {s.failed ? "failed" : "recent"} trace
            </button>
          )}
        </>
      ) : (
        <div className="callout amber">
          <CircleX size={19} />
          <span>
            No calls arrived in the measurement window. Inspect upstream services to locate the interruption.
          </span>
        </div>
      )}
    </>
  )
}

export function Guide({ m }: { m: Meta }) {
  return (
    <div className="guide">
      <div className="explanation">
        <h3>Run an on-call drill</h3>
        <p>
          Five HTTP services run locally. Watch a checkout request cross the network, then break a service and
          decide what to do.
        </p>
      </div>
      {[
        [
          NetworkIcon,
          "Trigger an incident",
          "Every drill introduces a checkout release. Try Payment outage to see why a recent deployment can be misleading. In Mystery incident, make a prediction before revealing the finding.",
        ],
        [
          Activity,
          "Inspect a failed request",
          "Select any service or trace for its span waterfall. The map shows four seconds of activity. An exclamation mark identifies the span where a fault began. The charts show the last minute.",
        ],
        [
          Bot,
          "Compare releases",
          `The investigator inspects ${m.currentSize} live requests and sends ${m.controlSize} isolated probes to the previous release. ${m.model ? modelName(m.model) + " can choose the first tool and classify the evidence." : "The evidence engine runs locally without a language model."}`,
        ],
        [
          LockKeyhole,
          "Review the operation",
          "Only you can approve the proposed action. Approval triggers a fresh comparison. Declining keeps the failure active for inspection.",
        ],
        [
          CircleCheck,
          "Verify recovery",
          `After the operation, ${m.verifySize} fresh requests must pass with no retained worker slots. A combined failure needs manual review.`,
        ],
        [
          Archive,
          "Keep the evidence",
          "Open a completed run from History. Download the report as Markdown or the full record as JSON.",
        ],
        [
          ChartNoAxesColumn,
          "Read the evaluations",
          "Compare measured trials on synthetic faults, including a healthy control. Results are saved captures, not production performance.",
        ],
        [
          Clock3,
          "Resume later",
          m.runner + " runs the workflow. The checkpoint survives a restart. Times are shown in UTC.",
        ],
      ].map(([Icon, title, copy]) => {
        const Symbol = Icon as typeof NetworkIcon
        return (
          <div className="tool" key={String(title)}>
            <span>
              <Symbol size={18} />
            </span>
            <div>
              <b>{String(title)}</b>
              <p>{String(copy)}</p>
            </div>
          </div>
        )
      })}
    </div>
  )
}
