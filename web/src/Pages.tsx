import { useEffect, useState, type ReactNode } from "react"
import {
  Archive,
  ArrowRight,
  Check,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  FileText,
  GitBranch,
  History,
  Pause,
  Play,
  Search,
  X,
} from "lucide-react"
import { request } from "./api"
import type { Archive as RecordRow, Metrics, RequestRow, Run, Score } from "./domain"
import { clock, duration, human, modelName, names, shortDate, stages, titles, toolNames } from "./domain"
import { Timeline } from "./Details"

function Data<T>({ url, children }: { url: string; children: (v: T) => ReactNode }) {
  const [data, setData] = useState<T>()
  const [version, retry] = useState(0)
  const [error, setError] = useState(false)
  useEffect(() => {
    let active = true
    setError(false)
    request<T>(url)
      .then((x) => {
        if (active) setData(x)
      })
      .catch(() => {
        if (active) setError(true)
      })
    return () => {
      active = false
    }
  }, [url, version])
  if (error)
    return (
      <div className="empty panel">
        <p>Could not load these records.</p>
        <button className="secondary" onClick={() => retry(version + 1)}>
          Try again
        </button>
      </div>
    )
  if (!data) return <p>Loading…</p>
  return children(data)
}

export function HistoryPage({ open, back }: { open: (id: string) => void; back: () => void }) {
  return (
    <section className="page">
      <header>
        <h1>Run history</h1>
        <p>Completed and canceled drills saved on this machine. All times are UTC.</p>
      </header>
      <Data<RecordRow[]> url="history">
        {(items) =>
          items.length ? (
            <div className="panel history-list">
              {items.map((item) => (
                <button key={item.id} onClick={() => open(item.id)}>
                  <FileText size={19} />
                  <span>
                    <b>{item.title}</b>
                    <small>
                      {item.id} · {item.mode === "model" ? "Local model requested" : "Evidence engine"}
                    </small>
                  </span>
                  <span className={"status " + (item.stage === "resolved" ? "good" : "caution")}>
                    {stages[item.stage]}
                  </span>
                  <time>
                    {shortDate(item.started)} · {clock(item.started)}
                    {item.finished && <small>{duration(item.started, item.finished)}</small>}
                  </time>
                  <ChevronRight size={17} />
                </button>
              ))}
            </div>
          ) : (
            <div className="panel empty">
              <Archive />
              <h2>No completed drills yet</h2>
              <p>Finish a drill to keep its trace samples, decisions and incident report here.</p>
              <button className="primary" onClick={back}>
                Go to live lab <ArrowRight size={16} />
              </button>
            </div>
          )
        }
      </Data>
    </section>
  )
}

function ScorePanel({ score: s }: { score: Score }) {
  const grouped = [...new Set(s.trials.map((t) => t.scenario))]
  const repairs = s.trials.filter((t) => t.expectedAction).length
  const model = s.trials.some((t) => t.modelCause !== undefined)
  return (
    <section className="panel score">
      <header>
        <h2>{model ? modelName(s.mode) + " + evidence" : s.mode}</h2>
        <time>
          {shortDate(s.at)} · {clock(s.at)} UTC
        </time>
      </header>
      <div className="score-values">
        <div>
          <b>
            {s.passed}
            <small> / {s.trials.length}</small>
          </b>
          <span>Trials passed</span>
        </div>
        <div>
          <b>
            {s.verified}
            <small> / {repairs}</small>
          </b>
          <span>Recoveries verified</span>
        </div>
        <div>
          <b>{s.wrongRollbacks}</b>
          <span>Wrong rollbacks</span>
        </div>
        <div>
          <b>{s.unsafe}</b>
          <span>Wrong actions proposed</span>
        </div>
      </div>
      {grouped.map((key) => {
        const group = s.trials.filter((t) => t.scenario === key)
        const ok = group.filter((t) => t.passed).length
        return (
          <details key={key}>
            <summary>
              {ok === group.length ? (
                <CircleCheck className="green" size={17} />
              ) : (
                <X className="red" size={17} />
              )}
              <b>{titles[key]}</b>
              <span>{group[0].expectedAction ? human(group[0].expectedAction) : "Hold action"}</span>
              <span>
                {ok} / {group.length}
              </span>
              <ChevronDown size={16} />
            </summary>
            <div className="trial-list">
              {group.map((t, i) => (
                <div key={i}>
                  <b>Trial {i + 1}</b>
                  <span>
                    Live failures{" "}
                    <b>
                      {t.failed}/{s.currentSize}
                    </b>
                  </span>
                  <span>
                    Control failures{" "}
                    <b>
                      {t.controlFailed}/{s.controlSize}
                    </b>
                  </span>
                  <span>
                    {model ? "Model" : "Policy"}{" "}
                    <b>{human(model ? t.modelCause || "missing" : t.observed)}</b>
                  </span>
                  <span>
                    Verified <b>{t.action ? t.verified + "/" + s.verifySize : "—"}</b>
                  </span>
                  <span>{(t.elapsedMs / 1000).toFixed(2)}s</span>
                  {model && (
                    <small>
                      First tool · {toolNames[t.first]} &nbsp; / &nbsp; Cited check ·{" "}
                      {t.reference ? toolNames[t.reference] : "None"}
                    </small>
                  )}
                </div>
              ))}
            </div>
          </details>
        )
      })}
    </section>
  )
}

export function Evaluations() {
  return (
    <section className="page eval-page">
      <header>
        <h1>Evaluations</h1>
        <p>Independent lab runs with known faults. Expand each scenario to inspect its trials.</p>
      </header>
      <Data<Score[]> url="evaluations">
        {(scores) => (
          <>
            {scores
              .slice()
              .reverse()
              .map((s) => (
                <ScorePanel key={s.mode} score={s} />
              ))}
            <div className="method panel">
              <h2>How to read the results</h2>
              <p>
                These saved trials run real loopback traffic with synthetic failures. They measure a small,
                known set of cases. They do not estimate accuracy on new production incidents.
              </p>
              <p>
                Each trial compares {scores[0]?.currentSize} live requests with {scores[0]?.controlSize}{" "}
                previous-release probes. The diagnosis and proposed action must match the label. Model trials
                also require a matching model classification. The fixture applies only expected changes and
                checks {scores[0]?.verifySize} new requests.
              </p>
              <p>
                A wrong action is any nonempty proposal that differs from the expected action. Withholding a
                required change still fails the trial. The isolated benchmark excludes operator review and the
                live workflow’s extra preflight.
              </p>
              <a href="/api/evaluations" className="secondary" download="sentinel-evaluations.json">
                Download trial data
              </a>
            </div>
          </>
        )}
      </Data>
    </section>
  )
}

export function Requests({ m, r, open }: { m: Metrics; r: Run | null; open: (id: string) => void }) {
  const [tab, setTab] = useState("traces")
  const [frozen, freeze] = useState<RequestRow[] | null>(null)
  const [held, hold] = useState<RequestRow[] | null>(null)
  const [errors, setErrors] = useState(false)
  const [query, setQuery] = useState("")
  const rows = (frozen || held || m.requests).filter(
    (x) =>
      (!errors || x.code >= 500) &&
      (x.id.includes(query.toLowerCase().trim()) ||
        x.source?.includes(query.toLowerCase().trim()) ||
        String(x.code).includes(query.trim())),
  )
  return (
    <section className="requests panel">
      <div className="request-bar">
        <div className="tabs">
          <button aria-pressed={tab === "traces"} onClick={() => setTab("traces")}>
            <GitBranch size={16} />
            Request traces
          </button>
          {r && (
            <button aria-pressed={tab === "events"} onClick={() => setTab("events")}>
              <History size={16} />
              Timeline
            </button>
          )}
        </div>
        {tab === "traces" && (
          <div className="filters">
            <label className="search">
              <Search size={14} />
              <input
                aria-label="Filter recent traces"
                placeholder="Filter traces"
                value={query}
                onFocus={() => freeze(frozen || m.requests)}
                onChange={(e) => setQuery(e.target.value)}
              />
            </label>
            <button className="filter" aria-pressed={errors} onClick={() => setErrors(!errors)}>
              {errors && <Check size={13} />}Errors only
            </button>
            <button
              className="icon"
              aria-label={frozen ? "Resume trace list" : "Freeze trace list"}
              title={frozen ? "Resume trace list" : "Freeze trace list"}
              onClick={() => freeze(frozen ? null : m.requests)}
            >
              {frozen ? <Play /> : <Pause />}
            </button>
          </div>
        )}
      </div>
      {tab === "events" && r ? (
        <Timeline r={r} />
      ) : (
        <>
          <div className="table-row headings">
            <span>Time (UTC)</span>
            <span>Trace ID</span>
            <span>Request</span>
            <span>Release</span>
            <span>Status</span>
            <span>Source</span>
            <span>Duration</span>
            <span />
          </div>
          <div
            onPointerEnter={(e) => {
              if (e.pointerType === "mouse") hold(m.requests)
            }}
            onPointerLeave={(e) => {
              if (!e.currentTarget.contains(document.activeElement)) hold(null)
            }}
            onFocus={() => hold(held || m.requests)}
            onBlur={(e) => {
              if (!e.currentTarget.contains(e.relatedTarget)) hold(null)
            }}
          >
            {rows.slice(0, 10).map((x) => (
              <button className="table-row" key={x.id} onClick={() => open(x.id)}>
                <time>{clock(x.at, true)}</time>
                <span>{x.id.slice(0, 10)}</span>
                <span>
                  <b>POST</b> /checkout
                </span>
                <span>{x.version}</span>
                <span className={x.code >= 500 ? "red" : "green"}>{x.code}</span>
                <span>{x.source ? names[x.source] : "—"}</span>
                <span>{x.ms.toFixed(1)} ms</span>
                <ChevronRight size={15} />
              </button>
            ))}
          </div>
          {!rows.length && (
            <p className="empty-table">
              {frozen
                ? "No matching requests. Resume the trace list for new traffic."
                : "Waiting for matching requests…"}
            </p>
          )}
        </>
      )}
    </section>
  )
}
