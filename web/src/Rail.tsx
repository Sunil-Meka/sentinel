import { useState } from "react"
import {
  ArrowRight,
  Bot,
  Boxes,
  Check,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  CircleDashed,
  CirclePause,
  ClipboardList,
  CopyCheck,
  CreditCard,
  FlaskConical,
  GitBranch,
  LoaderCircle,
  RotateCcw,
  ServerCrash,
  ShieldCheck,
  Shuffle,
  TriangleAlert,
  Zap,
} from "lucide-react"
import type { Action, Meta, Metrics, Mode, Run, Sample, Scenario } from "./domain"
import { clock, executing, modelName, pct, stages, terminal, titles, toolNames } from "./domain"

const presets = [
  { key: "pool", icon: ServerCrash, description: "Checkout runs out of workers", color: "blue" },
  { key: "payments", icon: CreditCard, description: "The primary provider goes offline", color: "violet" },
  { key: "inventory", icon: Boxes, description: "One replica misses its deadline", color: "amber" },
  { key: "compound", icon: GitBranch, description: "Two dependencies fail at once", color: "red" },
  { key: "mystery", icon: Shuffle, description: "Predict the fix before the reveal", color: "green" },
] as const

export type Guess = Action | "hold" | "skip"
export type Commands = {
  guess?: Guess
  reveal: (guess: Guess) => void
  busy: boolean
  start: (scenario: Scenario, mode: Mode) => void
  review: () => void
  reset: () => void
  report: () => void
  evidence: () => void
}
type Props = { m: Meta; r: Run | null; metrics: Metrics; commands: Commands }

function Setup({ m, commands }: { m: Meta; commands: Commands }) {
  const [scenario, setScenario] = useState<Scenario>("pool")
  const [mode, setMode] = useState<Mode>(m.model ? "model" : "evidence")
  return (
    <form
      className="rail panel setup"
      onSubmit={(e) => {
        e.preventDefault()
        commands.start(scenario, mode)
      }}
    >
      <h2>
        <FlaskConical />
        Incident lab
      </h2>
      <p>Choose a fault to inject into checkout. You decide whether to apply the fix.</p>
      <div className="mobile-presets">
        <select
          value={scenario}
          aria-label="Choose a fault"
          onChange={(e) => setScenario(e.target.value as Scenario)}
        >
          {presets.map(({ key }) => (
            <option value={key} key={key}>
              {titles[key]}
            </option>
          ))}
        </select>
        <ChevronDown size={16} />
      </div>
      <fieldset className="presets">
        <legend className="sr">Choose a fault</legend>
        {presets.map(({ key, icon: Icon, description, color }) => (
          <label key={key} className={"preset " + color + (scenario === key ? " chosen" : "")}>
            <input
              type="radio"
              name="scenario"
              value={key}
              checked={scenario === key}
              onChange={() => setScenario(key)}
            />
            <Icon className="preset-icon" size={21} />
            <span>
              <b>{titles[key]}</b>
              <small>{description}</small>
            </span>
            <i className="radio">{scenario === key && <Check size={12} strokeWidth={3} />}</i>
          </label>
        ))}
      </fieldset>
      <div className="agent-select">
        <label htmlFor="mode">
          <Bot size={17} />
          Investigator
        </label>
        {m.model ? (
          <div>
            <select id="mode" value={mode} onChange={(e) => setMode(e.target.value as Mode)}>
              <option value="model">{modelName(m.model)} + evidence</option>
              <option value="evidence">Evidence only</option>
            </select>
            <ChevronDown size={14} />
          </div>
        ) : (
          <span>Evidence only</span>
        )}
      </div>
      <button disabled={commands.busy} type="submit" className="primary">
        <Zap fill="currentColor" size={17} />
        Trigger incident
      </button>
    </form>
  )
}

function Progress({ m, metrics, r }: { m: Meta; metrics: Metrics; r: Run }) {
  const n = r.stage === "detecting" ? m.currentSize : r.stage === "verifying" ? m.verifySize : 0
  const detail = {
    detecting: "Watching the checkout error rate after deployment.",
    planning:
      r.mode === "model"
        ? "The local model is choosing a read-only tool. The first run may take a little longer."
        : "Selecting read-only evidence checks.",
    inspecting: "Comparing traces, worker usage and the previous release.",
    reasoning:
      r.mode === "model"
        ? "Comparing the local model’s assessment with independent evidence checks."
        : "Checking whether the evidence supports a single safe action.",
    rechecking: "Comparing fresh live and control requests before applying the change.",
    applying: "Applying the exact operation you approved.",
    verifying: "Measuring fresh checkout requests after the change.",
  } as Record<string, string>
  return (
    <div className="progress">
      <p>{detail[r.stage]}</p>
      {n > 0 && (
        <>
          <progress value={Math.min(n, metrics.progress)} max={n} aria-label="Request sample" />
          <small>
            {Math.min(n, metrics.progress)} / {n} requests
          </small>
        </>
      )}
    </div>
  )
}

function Strip({ sample: s, subtitle, fallback }: { sample: Sample; subtitle: string; fallback?: string }) {
  return (
    <span>
      <small>
        {s.version || fallback} · {subtitle}
      </small>
      <b>{s.total ? pct(s.failed, s.total) + " errors" : "Sampling…"}</b>
      {s.codes && (
        <span className="strip" aria-hidden="true">
          {s.codes.map((code, i) => (
            <i key={i} className={code >= 500 ? "bad" : "good"} />
          ))}
        </span>
      )}
      {s.total > 0 && (
        <small>
          {s.failed} of {s.total} failed
        </small>
      )}
    </span>
  )
}

export function Challenge({ r, commands }: { r: Run; commands: Pick<Commands, "reveal" | "evidence"> }) {
  const [selected, setSelected] = useState<Guess>()
  const c = r.case
  return (
    <section className="rail panel active-case challenge">
      <div className="case-label">
        <span>{r.id}</span>
        <small>Mystery incident</small>
      </div>
      <h2 className="blue">
        <Shuffle />
        What would you do?
      </h2>
      <p>Check the traces and make a prediction. Your answer won’t change the network.</p>
      <button className="compare" onClick={commands.evidence}>
        <Strip sample={c.live} subtitle="At alert" />
        <Strip sample={c.control} subtitle="Previous" />
        <ChevronRight size={16} />
      </button>
      <button className="more" onClick={commands.evidence}>
        <ClipboardList size={16} />
        Inspect evidence <ChevronRight size={14} />
      </button>
      <fieldset className="options">
        <legend className="sr">Your prediction</legend>
        {(
          [
            ["rollback", "Roll back checkout"],
            ["failover", "Switch payment providers"],
            ["drain", "Drain inventory replica B"],
            ["hold", "Escalate without making a change"],
          ] as const
        ).map(([key, title]) => (
          <label key={key}>
            <input type="radio" name="guess" value={key} onChange={() => setSelected(key)} />
            {title}
          </label>
        ))}
      </fieldset>
      <div className="case-bottom">
        <button
          className="primary"
          disabled={!selected}
          onClick={() => selected && commands.reveal(selected)}
        >
          Compare answers
        </button>
        <button className="reset" onClick={() => commands.reveal("skip")}>
          Reveal without guessing
        </button>
      </div>
    </section>
  )
}

export function Rail({ m, r, metrics, commands }: Props) {
  if (!r) return <Setup m={m} commands={commands} />
  const done = terminal(r),
    waiting = r.stage === "awaiting",
    verified = r.stage === "resolved"
  const f = r.finding,
    c = r.case
  if (r.scenario === "mystery" && !commands.guess && f && (waiting || r.stage === "escalated"))
    return <Challenge r={r} commands={commands} />
  const compared =
    r.scenario === "mystery" &&
    commands.guess &&
    commands.guess !== "skip" &&
    (waiting || r.stage === "escalated")
  const matched = commands.guess === (f?.action || "hold")
  const Icon = verified ? CircleCheck : waiting ? CirclePause : done ? TriangleAlert : LoaderCircle
  return (
    <section className="rail panel active-case">
      <div className="case-label">
        <span>{r.id}</span>
        <small>{r.mode === "model" && !c.warning ? modelName(c.model || m.model) : "Evidence only"}</small>
      </div>
      <h2 aria-live="polite" className={verified ? "green" : waiting || done ? "amber" : "blue"}>
        <Icon className={!done && !waiting ? "spin" : ""} />
        {stages[r.stage]}
      </h2>
      {compared && (
        <div className={"prediction " + (matched ? "green" : "amber")}>
          {matched ? "Your call matches the evidence." : "Sentinel reached a different conclusion."}
        </div>
      )}
      {!done && !waiting && <Progress m={m} metrics={metrics} r={r} />}
      {f ? (
        <div className="finding">
          <h3>{f.title}</h3>
          <p>{f.block || f.summary}</p>
          {c.warning && <small className="warning">{c.warning}</small>}
        </div>
      ) : null}
      {c.live.total > 0 && (
        <button className="compare" onClick={commands.evidence}>
          <Strip sample={c.live} subtitle="At alert" />
          <Strip sample={c.control} subtitle="Previous" fallback={m.stable} />
          <ChevronRight size={16} />
        </button>
      )}
      {f && (
        <button className="more" onClick={commands.evidence}>
          <ClipboardList size={16} />
          Inspect evidence <ChevronRight size={14} />
        </button>
      )}
      {!f && (
        <ol className="activity compact">
          {r.events
            .slice(-5)
            .reverse()
            .map((e, i) => (
              <li key={e.at + i}>
                <CircleCheck size={15} />
                <span>{e.tool ? toolNames[e.tool] : e.title}</span>
                <time>{clock(e.at)}</time>
              </li>
            ))}
          {r.stage === "inspecting" && (
            <li>
              <CircleDashed size={15} />
              <span>Gathering evidence</span>
            </li>
          )}
        </ol>
      )}
      <div className="case-bottom">
        {waiting && f && (
          <>
            <div className="proposed">
              <ShieldCheck size={20} />
              <span>
                <small>Proposed change</small>
                <b>{f.operation}</b>
              </span>
            </div>
            <button disabled={commands.busy} className="primary" onClick={commands.review}>
              Review change <ArrowRight size={17} />
            </button>
          </>
        )}
        {done && (
          <>
            <div className={"outcome " + (verified ? "green" : "amber")}>
              <CopyCheck size={19} />
              <span>
                {verified && r.verification
                  ? `${r.verification.total} of ${r.verification.total} verification requests passed`
                  : r.stage === "escalated" && f && !r.approved
                    ? "No change ran. Review the incident report before resetting."
                    : r.events.at(-1)?.detail}
              </span>
            </div>
            <button className="primary" onClick={commands.report}>
              <ClipboardList size={17} />
              View incident report
            </button>
          </>
        )}
        {!executing(r) && (
          <button disabled={commands.busy} className="reset" onClick={commands.reset}>
            <RotateCcw size={14} />
            {done ? "New drill" : "End drill"}
          </button>
        )}
      </div>
    </section>
  )
}
