import { useEffect, useState } from "react"
import type { Meta, Metrics, Run } from "./domain"

export async function request<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(
    "/api/" + path,
    body === undefined
      ? { signal }
      : {
          method: "POST",
          signal,
          headers: { "Content-Type": "application/json", "X-Sentinel": "console" },
          body: JSON.stringify(body),
        },
  )
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    throw new Error(data?.error || "The lab could not complete this request.")
  }
  return res.json()
}

export function useLive() {
  const [meta, setMeta] = useState<Meta>()
  const [metrics, setMetrics] = useState<Metrics>()
  const [run, setRun] = useState<Run | null>(null)
  const [online, setOnline] = useState(false)
  useEffect(() => {
    const live = new EventSource("/api/live")
    live.addEventListener("meta", (e) => setMeta(JSON.parse(e.data)))
    live.addEventListener("metrics", (e) => {
      setMetrics(JSON.parse(e.data))
      setOnline(true)
    })
    live.addEventListener("run", (e) => setRun(JSON.parse(e.data)))
    live.onerror = () => setOnline(false)
    return () => live.close()
  }, [])
  return { meta, metrics, run, online }
}
