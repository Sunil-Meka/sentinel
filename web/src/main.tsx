import { Minute } from "./Playback"
import { createRoot } from "react-dom/client"
import { useEffect, useRef, useState } from "react"
import {
  Activity,
  ChartNoAxesColumn,
  CircleHelp,
  GitBranch,
  History,
  Layers3,
  LoaderCircle,
  Radio,
  ShieldCheck,
  X,
} from "lucide-react"
import { request, useLive } from "./api"
import type { Run, Service, Trace } from "./domain"
import { executing, terminal } from "./domain"
import { Network } from "./Network"
import { Rail, type Commands, type Guess } from "./Rail"
import { Dialog, EvidenceView, Guide, Report, Review, ServiceView, TraceView } from "./Details"
import { Evaluations, HistoryPage, Requests } from "./Pages"
import "./styles.css"
import "./details.css"
import "./responsive.css"
import "./playback.css"

type Modal =
  | { kind: "guide" | "map" | "evidence" | "loading" }
  | { kind: "minute"; snapshot: NonNullable<ReturnType<typeof useLive>["metrics"]> }
  | { kind: "review" | "reset"; record: Run }
  | { kind: "service"; service: Service }
  | { kind: "trace"; trace: Trace }
  | { kind: "report"; r: Run }
const sections = [
  { id: "lab", icon: Activity, title: "Live lab" },
  { id: "history", icon: History, title: "History" },
  { id: "evaluations", icon: ChartNoAxesColumn, title: "Evaluations" },
]

function App() {
  const { meta, metrics, run, online } = useLive()
  const [page, setPage] = useState(location.hash.slice(1) || "lab")
  const [modal, setModal] = useState<Modal | null>(null)
  const [busy, setBusy] = useState(false)
  const [prediction, savePrediction] = useState<{ id: string; value: Guess }>()
  const [error, setError] = useState("")
  const requestSerial = useRef(0)
  function close() {
    requestSerial.current++
    setModal(null)
  }
  useEffect(() => {
    const update = () => {
      setPage(location.hash.slice(1) || "lab")
      close()
      scrollTo(0, 0)
    }
    window.addEventListener("hashchange", update)
    return () => window.removeEventListener("hashchange", update)
  }, [])
  useEffect(() => {
    if (page === "lab" && run?.stage === "detecting" && window.matchMedia("(max-width:970px)").matches) {
      const el = document.querySelector(".active-case")
      el?.scrollIntoView({
        block: "center",
        behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth",
      })
    }
  }, [run?.id, page])
  useEffect(() => {
    if (!error) return
    const t = setTimeout(() => setError(""), 6500)
    return () => clearTimeout(t)
  }, [error])
  async function showData(kind: "trace" | "report", id: string) {
    const n = ++requestSerial.current
    setModal({ kind: "loading" })
    try {
      const view: Modal =
        kind === "trace"
          ? { kind, trace: await request<Trace>("traces/" + id) }
          : { kind, r: await request<Run>("reports/" + id) }
      if (n === requestSerial.current) setModal(view)
    } catch (e) {
      if (n === requestSerial.current) {
        close()
        setError((e as Error).message)
      }
    }
  }
  async function mutate(url: string, data: unknown) {
    if (busy || !online) return
    setBusy(true)
    setError("")
    try {
      await request(url, data)
      close()
    } catch (e) {
      close()
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  if (!meta || !metrics)
    return (
      <div className="loading">
        <img src="/sentinel.svg" alt="" />
        <h1>Sentinel</h1>
        <p>
          <LoaderCircle size={18} className="spin" /> Connecting to the local lab…
        </p>
      </div>
    )
  const m = meta,
    v = metrics
  const changed = v.services.gateway?.failed
  const status = !online
    ? "Disconnected"
    : v.probeError
      ? "Probe failed"
      : run && executing(run)
        ? "Recovering"
        : changed
          ? "Degraded"
          : v.services.gateway
            ? "Healthy"
            : "Sampling"
  const guess = prediction && prediction.id === run?.id ? prediction.value : undefined
  const hide =
    run?.scenario === "mystery" &&
    !guess &&
    !run.approved &&
    (run.stage === "awaiting" || run.stage === "escalated")
  const commands: Commands = {
    guess,
    reveal: (value) => {
      if (run) savePrediction({ id: run.id, value })
    },
    busy: busy || !online,
    start: (scenario, mode) => mutate("runs", { scenario, mode }),
    review: () => {
      if (run) setModal({ kind: "review", record: run })
    },
    evidence: () => setModal({ kind: "evidence" }),
    reset: () => {
      if (run) terminal(run) ? reset(run) : setModal({ kind: "reset", record: run })
    },
    report: () => {
      if (run) setModal({ kind: "report", r: run })
    },
  }
  function reset(r: Run) {
    mutate("runs/" + r.id + "/reset", { revision: r.revision })
  }
  function decide(run: Run, decision: "approve" | "decline") {
    if (run)
      mutate("runs/" + run.id + "/decision", {
        decision,
        revision: run.revision,
        action: run.finding?.action,
      })
  }
  const network = {
    metrics: v,
    onMetrics: () => setModal({ kind: "minute", snapshot: v }),
    onNode: (service: Service) => setModal({ kind: "service", service }),
  }
  const dialog = (title: string, content: React.ReactNode, wide = false) => (
    <Dialog key={modal?.kind} title={title} close={close} wide={wide}>
      {content}
    </Dialog>
  )
  function renderModal() {
    if (!modal) return null
    switch (modal.kind) {
      case "loading":
        return dialog("Loading", <p>Retrieving the saved sample…</p>)
      case "guide":
        return dialog("How it works", <Guide m={m} />)
      case "service":
        return dialog(
          "Service details",
          <ServiceView service={modal.service} m={v} trace={(id) => showData("trace", id)} />,
        )
      case "trace":
        return dialog("Request waterfall", <TraceView replay t={modal.trace} />)
      case "minute":
        return dialog(
          "Last 60 seconds",
          <Minute metrics={modal.snapshot} trace={(id) => showData("trace", id)} />,
        )
      case "map":
        return dialog("Checkout network", <Network {...network} onExpand={close} expanded />, true)
      case "report":
        return dialog("Incident report · " + modal.r.id, <Report r={modal.r} />)
      case "review":
        return dialog(
          "Review change",
          <Review r={modal.record} busy={commands.busy} decide={(choice) => decide(modal.record, choice)} />,
        )
      case "reset":
        return run && !executing(run)
          ? dialog(
              "End this drill?",
              <>
                <p>
                  The sandbox will return to a healthy baseline. This run will be saved as canceled, without a
                  verified recovery.
                </p>
                <footer>
                  <button className="secondary" onClick={close}>
                    Keep investigating
                  </button>
                  <button className="primary" disabled={commands.busy} onClick={() => reset(modal.record)}>
                    End and reset
                  </button>
                </footer>
              </>,
            )
          : null
      case "evidence":
        return run ? dialog("Investigation evidence", <EvidenceView r={run} blind={hide} />) : null
    }
  }
  return (
    <>
      <a
        href="#main"
        className="skip"
        onClick={(e) => {
          e.preventDefault()
          document.querySelector<HTMLElement>("main")?.focus()
        }}
      >
        Skip to content
      </a>
      <header className="site-bar">
        <div className="frame">
          <a href="#lab" className="brand">
            <img src="/sentinel.svg" alt="" />
            Sentinel
          </a>
          <nav aria-label="Main">
            {sections.map(({ id, icon: Icon, title }) => (
              <a key={id} href={"#" + id} aria-current={page === id ? "page" : undefined}>
                <Icon size={16} />
                {title}
              </a>
            ))}
          </nav>
          <div className="right">
            <span className="sandbox">
              <ShieldCheck size={15} />
              Local sandbox
            </span>
            <button className="guide-link" onClick={() => setModal({ kind: "guide" })}>
              <CircleHelp size={17} />
              <span>Guide</span>
            </button>
          </div>
        </div>
      </header>
      <main className="frame" id="main" tabIndex={-1}>
        {!online && (
          <div className="offline" role="alert">
            Connection lost. Showing the last measurements while Sentinel reconnects.
          </div>
        )}
        {page === "history" ? (
          <HistoryPage
            open={(id) => showData("report", id)}
            back={() => {
              location.hash = "lab"
            }}
          />
        ) : page === "evaluations" ? (
          <Evaluations />
        ) : (
          <>
            <div className="page-heading">
              <div>
                <h1>Checkout network</h1>
                <span
                  className={
                    "status " + (status === "Healthy" ? "good" : status === "Degraded" ? "bad" : "caution")
                  }
                >
                  <i />
                  {status}
                </span>
              </div>
              <div className="deployment">
                <span title="Active checkout release">
                  <GitBranch />
                  {v.version || "—"}
                </span>
                <span title="Workflow engine">
                  <Layers3 />
                  {m.runner}
                </span>
                <span>
                  <Radio />
                  {online ? "Live" : "Offline"}
                </span>
              </div>
            </div>
            <div className="desk">
              <Network {...network} onExpand={() => setModal({ kind: "map" })} />
              <Rail m={m} metrics={v} r={run} commands={commands} />
            </div>
            <Requests
              key={run?.id || "baseline"}
              m={v}
              r={hide ? null : run}
              open={(id) => showData("trace", id)}
            />
          </>
        )}
      </main>
      {renderModal()}
      {error && (
        <div className="toast" role="alert">
          {error}
          <button className="icon" onClick={() => setError("")} aria-label="Dismiss">
            <X />
          </button>
        </div>
      )}
    </>
  )
}
createRoot(document.getElementById("root")!).render(<App />)
