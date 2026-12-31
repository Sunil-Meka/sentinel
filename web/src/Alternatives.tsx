import { useEffect, useRef, useState, type ReactNode } from "react"
import { ChevronDown, GitFork, LoaderCircle } from "lucide-react"
import type { Action, Sample } from "./domain"
import { request } from "./api"

export interface Comparison {
  started: string
  branches: {
    action: Action | ""
    start: { total: number; failed: number }
    sample: Sample
  }[]
}

const labels = {
  "": "No change",
  rollback: "Roll back checkout",
  failover: "Switch provider",
  drain: "Drain replica B",
}

type Detail = (s: Sample, title: string) => ReactNode

export function Outcomes({ data, detail }: { data: Comparison; detail: Detail }) {
  const [selected, select] = useState<number>()
  const { branches } = data
  const start = branches[0].start
  const same = branches.every((b) => b.start.failed === start.failed)
  const winners = branches.filter((b) => b.sample.failed === 0 && b.sample.occupied === 0)
  return (
    <section className="outcome-grid" aria-label="Alternative outcomes">
      <h3>
        {winners.length === 0
          ? "No single change restored checkout"
          : winners.length === 1 && winners[0].action
            ? "One change restored checkout"
            : "Measured outcomes"}
      </h3>
      <p>
        {same
          ? `Each copy started with ${start.failed} failures in ${start.total} requests.`
          : `Each copy ran ${start.total} initial requests. Starting failure counts varied.`}{" "}
        Select a row to inspect its traces.
      </p>
      {branches.map(({ action, sample: s }, i) => {
        const passing = s.total - s.failed
        const active = selected === i
        const tone = s.failed === 0 ? "green" : passing === 0 ? "red" : "amber"
        return (
          <div key={action}>
            <button
              className="outcome-row"
              aria-expanded={active}
              onClick={() => select(active ? undefined : i)}
            >
              <b>{labels[action]}</b>
              <span className="strip" aria-hidden="true">
                {s.codes?.map((code, k) => (
                  <i key={k} className={code >= 500 ? "bad" : "good"} />
                ))}
              </span>
              <span className={tone}>
                {passing}/{s.total} passed
              </span>
              <ChevronDown size={15} />
            </button>
            {active && detail(s, labels[action])}
          </div>
        )
      })}
      <p>
        Each row uses a separate copy of the original drill. These measurements leave the operator’s decision
        and live traffic unchanged.
      </p>
    </section>
  )
}

// The offline build imports only Outcomes. It contains no live controls.
export function Experiment({ id, detail }: { id: string; detail: Detail }) {
  const [data, setData] = useState<Comparison>()
  const [visible, show] = useState(false)
  const [error, setError] = useState("")
  const pending = useRef<AbortController | null>(null)
  useEffect(() => () => pending.current?.abort(), [])
  async function open() {
    if (visible) {
      show(false)
      pending.current?.abort()
      return
    }
    setError("")
    show(true)
    if (data) return
    const controller = new AbortController()
    pending.current = controller
    try {
      const result = await request<Comparison>("reports/" + id + "/compare", {}, controller.signal)
      if (!controller.signal.aborted) setData(result)
    } catch (e) {
      if (!controller.signal.aborted) {
        show(false)
        setError((e as Error).message)
      }
    }
  }
  return (
    <div className="experiment">
      <button className="experiment-toggle" aria-expanded={visible} onClick={open}>
        <GitFork size={18} />
        <span>
          <b>Compare fixes</b>
          <small>Test all three changes on isolated copies</small>
        </span>
        <ChevronDown size={17} />
      </button>
      {error && (
        <p role="alert" className="warning">
          {error}
        </p>
      )}
      {visible &&
        (data ? (
          <Outcomes data={data} detail={detail} />
        ) : (
          <p className="testing" role="status">
            <LoaderCircle size={17} className="spin" />
            Running checkout requests on four copies…
          </p>
        ))}
    </div>
  )
}
