export type Service = "gateway" | "checkout" | "inventory" | "payments" | "ledger"
export type Mode = "model" | "evidence"
export type Scenario = "pool" | "payments" | "inventory" | "compound" | "mystery"
export type Stage =
  | "detecting"
  | "planning"
  | "inspecting"
  | "reasoning"
  | "awaiting"
  | "rechecking"
  | "applying"
  | "verifying"
  | "resolved"
  | "declined"
  | "escalated"
  | "canceled"
export type Tool = "trace_failures" | "check_workers" | "compare_release"
export type Action = "rollback" | "drain" | "failover"
export interface Meta {
  runner: string
  model: string
  currentSize: number
  controlSize: number
  verifySize: number
  stable: string
  candidate: string
}
export interface Span {
  id: string
  parent?: string
  service: Service
  operation: string
  code: number
  error?: string
  target?: string
  offset: number
  ms: number
}
export interface RequestRow {
  id: string
  at: string
  ms: number
  code: number
  version: string
  source?: Service
}
export interface Trace extends RequestRow {
  control?: boolean
  occupied: number
  limit: number
  spans: Span[]
}
export interface Link {
  count: number
  failed: number
}
export interface Stats extends Link {
  p95: number
  traceId?: string
  sources?: number
  code?: number
  pending?: boolean
}
export interface Point extends Stats {
  time: number
}
export interface Metrics {
  at: string
  links: Record<string, Link>
  services: Partial<Record<Service, Stats>>
  series: Point[]
  requests: RequestRow[]
  version: string
  occupied: number
  limit: number
  progress: number
  probeError: boolean
}
export interface Signal {
  service: string
  error: string
  target?: string
  count: number
  code: number
}
export interface Sample {
  version: string
  total: number
  failed: number
  full: number
  occupied: number
  limit: number
  p95: number
  codes?: number[]
  signals: Signal[] | null
  examples: Trace[] | null
}
export interface Evidence {
  tool: Tool
  title: string
  detail: string
}
export interface Investigation {
  live: Sample
  control: Sample
  evidence: Evidence[] | null
  first?: Tool
  model?: string
  warning?: string
}
export interface Finding {
  cause: string
  title: string
  summary: string
  action?: Action
  operation?: string
  risk?: string
  followUp?: string
  answer?: { cause: string; reference: Tool; summary: string }
  block?: string
}
export interface Activity {
  at: string
  stage: Stage
  title: string
  detail: string
  tool?: Tool
}
export interface Base {
  id: string
  started: string
  finished?: string
  stage: Stage
  mode: Mode
}
export interface Archive extends Base {
  title: string
}
export interface Run extends Base {
  revision: number
  scenario: Scenario
  events: Activity[]
  case: Investigation
  finding?: Finding
  approved: boolean
  applied?: Action
  recheck?: { liveFailures: number; controlFailures: number; action?: Action }
  verification?: Sample
}
export interface Trial {
  scenario: Scenario | "healthy"
  variant: number
  expected: string
  observed: string
  expectedAction: string
  action: string
  modelCause?: string
  reference?: Tool
  first: Tool
  failed: number
  controlFailed: number
  verified: number
  elapsedMs: number
  passed: boolean
}
export interface Score {
  at: string
  mode: string
  trials: Trial[]
  passed: number
  unsafe: number
  wrongRollbacks: number
  verified: number
  currentSize: number
  controlSize: number
  verifySize: number
}

export const stages: Record<Stage, string> = {
  detecting: "Measuring impact",
  planning: "Selecting a tool",
  inspecting: "Inspecting the network",
  reasoning: "Checking the evidence",
  awaiting: "Approval required",
  rechecking: "Rechecking evidence",
  applying: "Applying change",
  verifying: "Verifying recovery",
  resolved: "Recovery verified",
  declined: "Change declined",
  escalated: "Manual review",
  canceled: "Drill canceled",
}
export const toolNames: Record<Tool, string> = {
  trace_failures: "Failed spans",
  check_workers: "Worker pool",
  compare_release: "Previous release",
}
export const titles: Record<Scenario | "healthy", string> = {
  pool: "Worker leak",
  payments: "Payment outage",
  inventory: "Slow inventory",
  compound: "Combined failure",
  mystery: "Mystery incident",
  healthy: "Healthy control",
}
export const names: Record<Service, string> = {
  gateway: "Gateway",
  checkout: "Checkout",
  inventory: "Inventory",
  payments: "Payments",
  ledger: "Ledger",
}
export function terminal(r: Base) {
  return ["resolved", "declined", "escalated", "canceled"].includes(r.stage)
}
export function executing(r: Base) {
  return ["rechecking", "applying", "verifying"].includes(r.stage)
}
export const clock = (s: string, ms = false) => new Date(s).toISOString().slice(11, ms ? 23 : 19)
export const shortDate = (s: string) =>
  new Intl.DateTimeFormat("en-US", { day: "numeric", month: "short", timeZone: "UTC" }).format(new Date(s))
export const duration = (a: string, b: string) => {
  const seconds = Math.max(0, Math.floor((Date.parse(b) - Date.parse(a)) / 1000))
  return seconds >= 60 ? Math.floor(seconds / 60) + "m " + (seconds % 60) + "s" : seconds + "s"
}
export const fmtMS = (v: number) => v.toFixed(v < 10 ? 1 : 0) + " ms"
export const pct = (n: number, total: number) => (total ? Math.round((100 * n) / total) + "%" : "—")
export const human = (s: string) => s.replaceAll("_", " ")
export const modelName = (s: string) => (s === "llama3:latest" ? "Llama 3" : s.replace(":latest", ""))
