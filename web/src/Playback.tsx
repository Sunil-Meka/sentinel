import { useEffect, useState } from "react"
import { GitBranch, Pause, Play, RotateCcw } from "lucide-react"
import { Plane } from "./Network"
import type { Metrics, Run, Service, Trace } from "./domain"
import { clock, fmtMS, names, pct } from "./domain"

// Reconstruct a single captured trace. Span offsets are relative to the
// gateway's monotonic clock. No new network probes are sent during playback.
function frame(t: Trace, ms: number) {
  const graph: Pick<Metrics, "services" | "links"> = { services: {}, links: {} }
  let active: Service | undefined
  for (const s of t.spans) {
    if (s.offset > ms) continue
    const ended = ms >= t.ms || ms >= s.offset + s.ms
    const failed = Number(ended && s.code >= 500)
    const p: NonNullable<(typeof graph.services)[Service]> = (graph.services[s.service] ??= {
      count: 0,
      failed: 0,
      p95: 0,
      sources: 0,
    })
    p.count++
    p.pending = !ended
    p.code = ended ? s.code : undefined
    p.failed += failed
    p.p95 = Math.max(p.p95, Math.min(s.ms, ms - s.offset))
    if (ended && s.error) p.sources = (p.sources || 0) + 1
    if (!ended) active = s.service
    if (!s.parent) continue
    const parent = t.spans.find((x) => x.id === s.parent)
    if (parent) {
      const edge = (graph.links[parent.service + "/" + s.service] ??= { count: 0, failed: 0 })
      edge.count++
      edge.failed += failed
    }
  }
  return { graph, active }
}

export function Playback({ t }: { t: Trace }) {
  const [position, setPosition] = useState(1)
  const [playing, setPlaying] = useState(false)
  useEffect(() => {
    if (!playing) return
    const start = performance.now(),
      offset = position
    let id = 0
    function draw(now: number) {
      const next = Math.min(1, offset + (now - start) / 5500)
      setPosition(next)
      if (next === 1) setPlaying(false)
      else id = requestAnimationFrame(draw)
    }
    id = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(id)
    // The starting position is sampled once per play. Seeking pauses playback.
  }, [playing, t.id])
  const ms = t.ms * position
  const { graph, active } = frame(t, ms)
  const Icon = playing ? Pause : position === 1 ? RotateCcw : Play
  function toggle() {
    if (position === 1) setPosition(0)
    setPlaying(!playing)
  }
  return (
    <div className="playback">
      <Plane graph={graph} active={active} paused />
      <div className="transport">
        <button className="secondary" onClick={toggle}>
          <Icon size={14} />
          {playing ? "Pause" : position === 1 ? "Replay" : "Play"}
        </button>
        <input
          type="range"
          min={0}
          max={1000}
          value={Math.round(position * 1000)}
          aria-label="Time within request"
          aria-valuetext={ms.toFixed(2) + " milliseconds"}
          onChange={(e) => {
            setPlaying(false)
            setPosition(Number(e.target.value) / 1000)
          }}
        />
        <output>{ms.toFixed(2)} ms</output>
      </div>
      <div className="play-status">
        <span>
          {active ? names[active] + " is handling the request" : `HTTP ${t.code} · ${fmtMS(t.ms)} elapsed`}
        </span>
        <span>Slowed to 5.5s</span>
      </div>
    </div>
  )
}

export function Recording({ r }: { r: Run }) {
  const clips = [
    ...(r.case.live.examples?.map((t) => ({ t, title: "Incident" })) || []),
    ...(r.case.control.examples?.map((t) => ({ t, title: "Control" })) || []),
    ...(r.verification?.examples?.map((t) => ({ t, title: "After fix" })) || []),
  ]
  const [index, setIndex] = useState(0)
  const clip = clips[index]
  if (!clip) return <p>No trace samples were recorded before the drill ended.</p>
  return (
    <>
      <div className="clip-buttons">
        {clips.map(({ t, title }, i) => (
          <button key={t.id} aria-pressed={i === index} onClick={() => setIndex(i)}>
            {title} · {t.code}
          </button>
        ))}
      </div>
      <Playback key={clip.t.id} t={clip.t} />
      <small>
        Recorded {clock(clip.t.at, true)} UTC · {clip.t.version} · {clip.t.id.slice(0, 8)}. Scrub through the
        original span timings. Playback never changes the lab.
      </small>
    </>
  )
}

export function Minute({ metrics: m, trace }: { metrics: Metrics; trace: (id: string) => void }) {
  const seconds = m.series.slice(0, -1)
  const [index, select] = useState(() => {
    for (let i = seconds.length - 1; i >= 0; i--) {
      if (seconds[i].failed) return i
    }
    return seconds.length - 1
  })
  const peak = Math.max(1, ...seconds.map((s) => s.count))
  const point = seconds[index]
  const time = (sec: number) => clock(new Date(sec * 1000).toISOString())
  return (
    <>
      <div className="explanation">
        <h3>Checkout traffic</h3>
        <p>
          One bar per completed second. Select a bar to inspect a request. Blank seconds have no measurements.
        </p>
      </div>
      <div className="minute">
        {seconds.map((s, i) => (
          <button
            key={s.time}
            aria-label={time(s.time) + " UTC, " + s.count + " calls, " + s.failed + " failed"}
            aria-pressed={index === i}
            onClick={() => select(i)}
            onMouseEnter={() => select(i)}
          >
            <i style={{ height: (100 * s.failed) / peak + "%" }} />
            <i style={{ height: (100 * (s.count - s.failed)) / peak + "%" }} />
          </button>
        ))}
      </div>
      <input
        className="minute-cursor"
        type="range"
        min={0}
        max={seconds.length - 1}
        value={index}
        aria-label="Selected second"
        aria-valuetext={time(point.time) + " UTC"}
        onChange={(e) => select(Number(e.target.value))}
      />
      <div className="play-status">
        <span>{time(seconds[0].time)}</span>
        <span>{time(seconds[seconds.length - 1].time)} UTC</span>
      </div>
      <div className="minute-detail">
        <h3>{time(point.time)} UTC</h3>
        {point.count ? (
          <>
            <div className="trace-stats">
              <span>{point.count} requests</span>
              <span className={point.failed ? "red" : "green"}>{pct(point.failed, point.count)} errors</span>
              <span>p95 {fmtMS(point.p95)}</span>
            </div>
            {point.traceId && (
              <button className="secondary" onClick={() => trace(point.traceId!)}>
                <GitBranch size={15} />
                Open {point.failed ? "failed" : "sample"} trace
              </button>
            )}
          </>
        ) : (
          <p>No requests recorded.</p>
        )}
      </div>
    </>
  )
}
