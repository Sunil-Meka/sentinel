import { useState } from "react"
import { createRoot } from "react-dom/client"
import {
  ArrowRight,
  Check,
  CircleCheck,
  CircleHelp,
  ClipboardList,
  History,
  Play,
  GitFork,
  ShieldCheck,
  TriangleAlert,
} from "lucide-react"
import { Challenge, type Guess } from "./Rail"
import { Outcomes, type Comparison } from "./Alternatives"
import { Dialog, EvidenceView, Timeline, TraceView, SampleView } from "./Details"
import { Playback } from "./Playback"
import { modelName, type Run } from "./domain"
import "./styles.css"
import "./details.css"
import "./responsive.css"
import "./playback.css"
import "./tour.css"

// The tour is a standalone build. Only the checked-in, synthetic case exports
// are injected. It does not import the live stream or any mutation endpoints.
declare const __SENTINEL_CASES__: Run[]
declare const __SENTINEL_ALTERNATIVES__: Record<string, Comparison>
declare const __SENTINEL_ICON__: string

const hosted = ["http:", "https:"].includes(location.protocol)
const cases = __SENTINEL_CASES__
const labels = ["HTTP 502", "HTTP 503", "HTTP 504", "Mixed errors"]
const questions = [
  "Would you roll back checkout?",
  "Did this release exhaust its workers?",
  "Why does every other request fail?",
  "Can one change fix both errors?",
]

function Tour() {
  const [index, choose] = useState(0)
  const [answers, save] = useState<Record<string, Guess>>({})
  const [selected, select] = useState("")
  const [modal, show] = useState<"evidence" | "about" | "timeline" | "alternatives" | null>(null)
  const r = cases[index]
  const answer = answers[r.id]
  const f = r.finding!
  const matched = (f.action || "hold") === answer
  const clips = [
    ...(r.case.live.examples || []).map((t) => ({ t, label: "Incident" })),
    ...(r.case.control.examples || []).map((t) => ({ t, label: "Previous" })),
    ...(answer ? r.verification?.examples || [] : []).map((t) => ({ t, label: "After fix" })),
  ]
  const { t } = clips.find((x) => x.t.id === selected) || clips[0]
  const reveal = (guess: Guess) => {
    save({ ...answers, [r.id]: guess })
    select(r.verification?.examples?.[0]?.id || "")
  }
  function move(i: number) {
    choose(i)
    select("")
    scrollTo(0, 0)
  }
  return (
    <div className="tour">
      <header className="site-bar">
        <div className="frame">
          <div className="brand">
            <img alt="" src={__SENTINEL_ICON__} />
            Sentinel
          </div>
          <span className="tour-badge">Recorded lab</span>
          <button className="guide-link" onClick={() => show("about")}>
            <CircleHelp size={17} />
            About this tour
          </button>
        </div>
      </header>
      <main className="frame">
        <div className="tour-title">
          <div>
            <h1>{questions[index]}</h1>
            <p>Checkout errors appeared after a deployment. Explore traces from four recorded drills.</p>
          </div>
          {hosted && (
            <div className="tour-links">
              <a href="./">
                <Play size={15} aria-hidden="true" /> Watch demo
              </a>
              <a href="https://github.com/Sunil-Meka/sentinel">
                GitHub <span aria-hidden="true">↗</span>
              </a>
            </div>
          )}
        </div>
        <nav className="case-nav" aria-label="Recorded incidents">
          {cases.map((run, i) => (
            <button key={run.id} aria-pressed={i === index} onClick={() => move(i)}>
              {answers[run.id] ? <Check size={15} /> : <i />}
              {labels[i]}
            </button>
          ))}
          <span>
            {Object.keys(answers).length} of {cases.length} revealed
          </span>
        </nav>
        <div className="desk">
          <section className="panel tour-map">
            <div className="clip-buttons">
              {clips.map(({ t: clip, label }) => (
                <button key={clip.id} aria-pressed={clip.id === t.id} onClick={() => select(clip.id)}>
                  {label} · {clip.code}
                </button>
              ))}
            </div>
            <Playback key={t.id} t={t} />
          </section>
          {!answer ? (
            <Challenge key={r.id} r={r} commands={{ reveal, evidence: () => show("evidence") }} />
          ) : (
            <section className="rail panel result">
              <div className="case-label">
                <span>{r.id}</span>
                <small>{modelName(r.case.model || "")}</small>
              </div>
              <h2 className={matched || answer === "skip" ? "green" : "amber"}>
                {matched || answer === "skip" ? <CircleCheck /> : <TriangleAlert />}
                {answer === "skip"
                  ? "Recorded decision"
                  : matched
                    ? "Your call matched"
                    : "A different intervention"}
              </h2>
              <div className="finding">
                <h3>{f.title}</h3>
                <p>{f.summary}</p>
              </div>
              <div className="callout green">
                <ShieldCheck size={19} />
                <div>
                  <b>{f.operation || "Escalate for manual review"}</b>
                  <p>
                    {r.verification
                      ? `The operator approved this change. All ${r.verification.total} new checkout requests passed.`
                      : "Sentinel withheld a change. The recorded incident ended without a verified recovery."}
                  </p>
                </div>
              </div>
              <button className="more" onClick={() => show("evidence")}>
                <ClipboardList size={16} />
                Inspect evidence
              </button>
              <button className="more" onClick={() => show("alternatives")}>
                <GitFork size={16} />
                Compare fixes
              </button>
              <button className="more" onClick={() => show("timeline")}>
                <History size={16} />
                View timeline
              </button>
              <div className="case-bottom">
                {index === cases.length - 1 ? (
                  <button
                    className="primary"
                    onClick={() => {
                      save({})
                      move(0)
                    }}
                  >
                    Restart tour
                  </button>
                ) : (
                  <button className="primary" onClick={() => move(index + 1)}>
                    Next drill <ArrowRight size={16} />
                  </button>
                )}
              </div>
            </section>
          )}
        </div>
        <section className="panel tour-waterfall">
          <h2>Selected request</h2>
          <TraceView t={t} />
        </section>
        <p className="tour-note">
          Captured with Go, OpenTelemetry, Temporal and a local Llama 3 model. All traffic is synthetic. This
          file runs offline.
        </p>
      </main>
      {modal && (
        <Dialog
          title={
            modal === "about"
              ? "About Sentinel"
              : modal === "timeline"
                ? "Recorded timeline · UTC"
                : modal === "alternatives"
                  ? "Recorded alternatives"
                  : "Investigation evidence"
          }
          close={() => show(null)}
        >
          {modal === "about" ? (
            <div className="explanation">
              <h3>When is a rollback justified?</h3>
              <p>
                Sentinel runs five Go HTTP services locally. One checkout release goes live as a fault
                appears. A read-only investigator inspects the request path, worker usage and a small sample
                from the previous release.
              </p>
              <p>
                The model chooses the first tool and assesses the evidence. Independent checks constrain the
                action. After operator approval the workflow retests the hypothesis, applies a sandbox change
                and verifies recovery.
              </p>
              <p>
                These are recorded examples of that workflow. Replay a request, inspect the evidence and
                predict the safest operation. The original timestamps have been slowed down for playback. Your
                predictions stay in this tab.
              </p>
            </div>
          ) : modal === "alternatives" ? (
            <Outcomes
              data={__SENTINEL_ALTERNATIVES__[r.id]}
              detail={(s, label) => <SampleView s={s} label={label} />}
            />
          ) : modal === "timeline" ? (
            <Timeline r={r} />
          ) : (
            <EvidenceView r={r} blind={!answer} />
          )}
        </Dialog>
      )}
    </div>
  )
}
createRoot(document.getElementById("root")!).render(<Tour />)
