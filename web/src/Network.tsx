import { useId, useState, type CSSProperties } from "react"
import {
  Activity,
  ChevronRight,
  Expand,
  Minimize2,
  Pause,
  Play,
  Route,
  Timer,
  TriangleAlert,
} from "lucide-react"
import Hardware from "./Hardware"
import type { Metrics, Service, Stats } from "./domain"
import { fmtMS, names, pct } from "./domain"

const location: Record<Service, [number, number]> = {
  gateway: [115, 215],
  checkout: [360, 215],
  inventory: [615, 94],
  payments: [615, 336],
  ledger: [874, 215],
}
const links: [Service, Service][] = [
  ["gateway", "checkout"],
  ["checkout", "inventory"],
  ["checkout", "payments"],
  ["inventory", "ledger"],
  ["payments", "ledger"],
]
const health = (s?: Stats) => (!s?.count ? "quiet" : s.failed ? "bad" : "good")
const rate = (s?: Stats) =>
  !s?.count
    ? "Idle"
    : s.pending
      ? "In flight"
      : s.code
        ? "HTTP " + s.code
        : s.failed
          ? pct(s.failed, s.count) + " errors"
          : fmtMS(s.p95)

function Spark({ values, unit }: { values: (number | null)[]; unit: string }) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, "")
  const top = Math.max(1, ...values.map((v) => v ?? 0))
  const points = values.map((v, i) =>
    v == null ? null : [(i * 177) / Math.max(1, values.length - 1), 36 - (32 * v) / top],
  )
  const segments: number[][][] = []
  for (let i = 0; i < points.length; i++) {
    const p = points[i]
    if (!p) continue
    if (!points[i - 1]) segments.push([])
    segments[segments.length - 1].push(p)
  }
  const end = points.at(-1)
  return (
    <svg
      viewBox="-2 0 181 42"
      preserveAspectRatio="none"
      className="spark"
      role="img"
      aria-label={unit + " over 60 seconds"}
    >
      <defs>
        <linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".22" />
          <stop offset="1" stopColor="currentColor" stopOpacity=".015" />
        </linearGradient>
      </defs>
      <path d="M0 36h177" stroke="currentColor" strokeOpacity=".25" strokeDasharray="2 4" />
      {segments.map((s, i) => {
        const path = "M" + s.map((p) => p.join(",")).join(" L")
        return (
          <g key={i}>
            <path d={path + " V39 H" + s[0][0] + "Z"} fill={"url(#" + id + ")"} />
            <path
              d={path}
              fill="none"
              stroke="currentColor"
              strokeWidth="1.6"
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
            />
          </g>
        )
      })}
      {end && <circle cx={end[0]} cy={end[1]} r="2.4" fill="currentColor" />}
    </svg>
  )
}

export function Signals({ metrics: m }: { metrics: Metrics }) {
  const gateway = m.services.gateway
  const complete = m.series.slice(0, -1)
  const series = complete.slice(
    Math.max(
      0,
      complete.findIndex((p) => p.count > 0),
    ),
  )
  const throughput = series.at(-1)?.count
  return (
    <div className="signals">
      <div className="metric blue">
        <div>
          <span>
            <Activity /> Throughput
          </span>
          <strong>
            {throughput || "—"} <small>req/s</small>
          </strong>
        </div>
        <Spark values={series.map((p) => p.count || null)} unit="Requests" />
      </div>
      <div className={"metric " + (gateway?.failed ? "red" : "green")}>
        <div>
          <span>
            <TriangleAlert /> Error rate
          </span>
          <strong>
            {gateway?.count ? ((gateway.failed / gateway.count) * 100).toFixed(1) : "—"}
            <small>%</small>
          </strong>
        </div>
        <Spark values={series.map((p) => (p.count ? (100 * p.failed) / p.count : null))} unit="Error rate" />
      </div>
      <div className="metric violet">
        <div>
          <span>
            <Timer /> p95 latency
          </span>
          <strong>
            {gateway?.count ? gateway.p95.toFixed(1) : "—"} <small>ms</small>
          </strong>
        </div>
        <Spark values={series.map((p) => (p.count ? p.p95 : null))} unit="Latency" />
      </div>
    </div>
  )
}

type MapProps = {
  metrics: Metrics
  onNode: (key: Service) => void
  onExpand: () => void
  onMetrics: () => void
  expanded?: boolean
}

export function Network({ metrics, onNode, onExpand, onMetrics, expanded = false }: MapProps) {
  const [paused, setPaused] = useState(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches)
  return (
    <section className={"network panel" + (expanded ? " expanded" : "")} aria-label="Live service map">
      <div className="map-bar">
        <h2>
          <Route size={18} />
          Service map
        </h2>
        <div className="map-tools">
          <button
            className="icon"
            onClick={() => setPaused(!paused)}
            aria-label={paused ? "Play packet motion" : "Pause packet motion"}
            title={paused ? "Play packet motion" : "Pause packet motion"}
          >
            {paused ? <Play /> : <Pause />}
          </button>
          <button
            className="icon"
            onClick={onExpand}
            aria-label={expanded ? "Close expanded map" : "Expand map"}
            title={expanded ? "Close expanded map" : "Expand map"}
          >
            {expanded ? <Minimize2 /> : <Expand />}
          </button>
        </div>
      </div>
      <Plane graph={metrics} onNode={onNode} paused={paused} />
      <div className="map-caption">
        <span>
          <i className="key good" />
          Healthy
        </span>
        <span>
          <i className="key bad" />
          Errors
        </span>
        <span>
          <i className="key quiet" />
          Idle
        </span>
        <span>
          <i className="small-marker">!</i>Source
        </span>
        <button onClick={onMetrics} className="chart-open">
          Last 60s <ChevronRight size={13} />
        </button>
      </div>
      <Signals metrics={metrics} />
    </section>
  )
}

type PlaneProps = {
  graph: Pick<Metrics, "services" | "links">
  paused: boolean
  onNode?: (key: Service) => void
  active?: Service
}

export function Plane({ graph, paused, onNode, active: current }: PlaneProps) {
  const uid = useId().replace(/[^a-zA-Z0-9]/g, "")
  const services = graph.services
  const [hover, setHover] = useState<Service | null>(null)
  return (
    <div className="map">
      <svg className="routes" aria-hidden="true" viewBox="0 0 1000 450" preserveAspectRatio="none">
        <defs>
          <pattern id={uid + "grid"} width="88" height="42" patternUnits="userSpaceOnUse" x="8" y="5">
            <path
              d="M0 0 88 42M0 42 88 0"
              fill="none"
              stroke="#769bcc"
              strokeWidth=".7"
              strokeOpacity=".15"
            />
            <circle cx="44" cy="21" r="1.1" fill="#8ebced" opacity=".22" />
          </pattern>
          <radialGradient id={uid + "halo"}>
            <stop stopColor="#ffffff" />
            <stop offset=".22" stopColor="currentColor" />
            <stop offset="1" stopColor="currentColor" stopOpacity="0" />
          </radialGradient>
        </defs>
        <rect width="1000" height="450" fill={"url(#" + uid + "grid)"} />
        {links.map(([from, to], i) => {
          const [x, y] = location[from],
            [u, v] = location[to]
          const route = `M${x},${y} L${u},${v}`
          const edge = graph.links?.[from + "/" + to]
          const active = !!edge?.count
          const broken = active && edge.failed > 0
          const level = !active ? "quiet" : broken ? "bad" : "flow"
          return (
            <g
              key={from + to}
              className={"link " + level}
              opacity={hover && hover !== from && hover !== to ? 0.3 : 1}
            >
              <path d={route} stroke="#07101c" strokeWidth="8" />
              <path d={route} stroke="currentColor" strokeWidth="6" strokeOpacity=".12" />
              <path
                d={route}
                stroke="currentColor"
                strokeOpacity=".76"
                strokeWidth="1.6"
                strokeDasharray={active ? "none" : "5 7"}
              />
              <path
                d="M-5-5 1 0-5 5"
                transform={`translate(${(x + u) / 2} ${(y + v) / 2}) rotate(${(Math.atan2(v - y, u - x) * 180) / Math.PI})`}
                fill="none"
                stroke="currentColor"
                strokeWidth="2.5"
                strokeLinecap="round"
              />
              {active && !paused ? (
                <g>
                  <circle r="11" fill="currentColor" opacity=".15" />
                  <circle r="4.5" fill="currentColor" />
                  <circle r="2.2" fill="#fff" />
                  <animateMotion
                    dur={broken ? "1.75s" : "2.45s"}
                    begin={-(i % 3) * 0.84 + "s"}
                    repeatCount="indefinite"
                    path={route}
                  />
                </g>
              ) : null}
            </g>
          )
        })}
      </svg>
      {(Object.keys(location) as Service[]).map((key) => {
        const [x, y] = location[key]
        const state = health(services[key])
        const source = !!services[key]?.sources
        const label = current === key ? "In flight" : rate(services[key])
        return (
          <button
            key={key}
            disabled={!onNode}
            className={"device " + state + (source ? " source" : "") + (current === key ? " processing" : "")}
            style={{ left: x / 10 + "%", top: y / 4.5 + "%" } as CSSProperties}
            onMouseEnter={() => setHover(key)}
            onMouseLeave={() => setHover(null)}
            onClick={() => onNode?.(key)}
          >
            {onNode && <span className="sr">Inspect </span>}
            <Hardware service={key} />
            {source && (
              <span className="fault-marker" aria-hidden="true">
                !
              </span>
            )}
            <span className="device-label">
              <strong>
                <i />
                {names[key]}
              </strong>
              <small>{label}</small>
            </span>
            {source && <span className="sr">Failure source</span>}
          </button>
        )
      })}
    </div>
  )
}
