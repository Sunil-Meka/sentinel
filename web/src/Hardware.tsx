import { memo, useId } from "react"
import { Network, ShoppingCart, CreditCard } from "lucide-react"
import type { Service } from "./domain"

// Each device is drawn directly in the same isometric projection as the links.
// One inherited signal color changes the lamps, rims and reflections together.
function Hardware({ service }: { service: Service }) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, "")
  const paint = (name: string) => "url(#" + id + name + ")"
  const edge = "M-51 0 -5 -23 Q0 -25.5 5 -23 L51 0 Q55 2 51 4 L5 27 Q0 29.5 -5 27 L-51 4 Q-55 2 -51 0Z"
  const deck = (y: number, scale: number, lit = false) => (
    <g transform={`translate(0 ${y}) scale(${scale})`} strokeLinejoin="round">
      <path d="M-53 2v10q0 1 2 2L-5 37q5 2.5 10 0l46-23q2-1 2-2V2Z" fill={paint("case")} stroke="#0b1c30" />
      <path
        d="M-52 9 -5 32 Q0 34.5 5 32 L52 9"
        fill="none"
        stroke="currentColor"
        opacity={lit ? 0.8 : 0.15}
        strokeWidth={lit ? 1.7 : 1}
      />
      <path d={edge} fill={paint("top")} stroke="#7ea4ca" strokeWidth=".95" />
      <path
        d={edge}
        fill={paint("wash")}
        stroke="currentColor"
        strokeOpacity={lit ? 0.8 : 0.25}
        strokeWidth="1.1"
      />
      <path d="M-49 4 -5 26 Q0 28.5 5 26 L49 4" fill="none" stroke="#d0ecff" strokeOpacity=".45" />
      <path d="M-42 11.5l10 5" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" />
      {[-27, -23, -19].map((x) => (
        <circle key={x} cx={x} cy={(x + 42) / 2 + 11.5} r="1.2" fill="#93abc3" />
      ))}
      <path d="M23 21 44 10.5" stroke="#061226" strokeWidth="2" />
    </g>
  )
  const cube = (x: number, y: number) => (
    <g transform={`translate(${x} ${y})`} strokeLinejoin="round" stroke="currentColor" strokeWidth="1">
      <path d="M-20 0v21l20 10 20-10V0Z" fill={paint("case")} />
      <path d="M0 10v21l20-10V0Z" fill="currentColor" fillOpacity=".3" />
      <path d="M-20 0 0-10 20 0 0 10Z" fill={paint("cube")} />
      <path d="M-9-5 10 5v7l4-2V3L-5-7Z" fill="#c6eeff" fillOpacity=".7" stroke="none" />
      <path d="m-15 16 7 3.5" strokeWidth="2" />
    </g>
  )
  const glyph = {
    gateway: Network,
    checkout: ShoppingCart,
    payments: CreditCard,
    inventory: Network,
    ledger: Network,
  }[service]
  const Mark = glyph
  return (
    <svg className="machine" aria-hidden="true" viewBox="-80 -98 160 160">
      <defs>
        <linearGradient id={id + "case"}>
          <stop stopColor="#223b58" />
          <stop offset=".48" stopColor="#172741" />
          <stop offset=".51" stopColor="#0a1425" />
          <stop offset="1" stopColor="#18324d" />
        </linearGradient>
        <linearGradient id={id + "top"} x1="0" y1="1" x2=".2" y2="0">
          <stop stopColor="#263f5a" />
          <stop offset="1" stopColor="#182e47" />
        </linearGradient>
        <linearGradient id={id + "cube"} x2="1" y2=".3">
          <stop stopColor="#c2e3ff" />
          <stop offset="1" stopColor="currentColor" />
        </linearGradient>
        <linearGradient id={id + "wash"} x1="0" y1="1" x2="0" y2="0">
          <stop stopColor="currentColor" stopOpacity=".06" />
          <stop offset="1" stopColor="currentColor" stopOpacity=".4" />
        </linearGradient>
        <radialGradient id={id + "ground"}>
          <stop stopColor="currentColor" stopOpacity=".46" />
          <stop offset=".58" stopColor="currentColor" stopOpacity=".14" />
          <stop offset="1" stopColor="currentColor" stopOpacity="0" />
        </radialGradient>
      </defs>
      <ellipse cy="6" rx="80" ry="49" fill={paint("ground")} />
      <path
        d={edge}
        transform="translate(0 6) scale(1.28)"
        fill="#0d1929"
        fillOpacity=".42"
        stroke="currentColor"
        strokeWidth=".8"
        strokeOpacity=".36"
      />
      {deck(-8, 1.03, true)}
      {service === "inventory" ? (
        <>
          {cube(0, -43)}
          {cube(-21, -32)}
          {cube(21, -32)}
          {cube(0, -56)}
        </>
      ) : service === "ledger" ? (
        <>
          {[-20, -35, -50].map((y) => (
            <g key={y} transform={"translate(0 " + y + ")"}>
              <path
                d="M-34 0V12C-34 33 34 33 34 12V0"
                fill={paint("case")}
                stroke="#7494b7"
                strokeWidth=".8"
              />
              <ellipse rx="34" ry="15" fill={paint("top")} stroke="currentColor" strokeWidth="1.5" />
              <ellipse rx="33" ry="14" fill={paint("wash")} />
              <path d="M-31 12C-21 27 24 26 31 12" stroke="currentColor" strokeOpacity=".48" fill="none" />
              <circle cx="-16" cy="18" r="1.8" fill="currentColor" />
            </g>
          ))}
          <ellipse rx="24" ry="9.5" cy="-50" stroke="currentColor" strokeOpacity=".6" fill="none" />
        </>
      ) : (
        <>
          {deck(-24, 0.92)}
          {service === "checkout" && deck(-40, 0.92, true)}
          {service === "payments" && (
            <g transform="translate(0 -21)">
              <path
                d="M-38 -15 7 -35Q10-36 14-34L37-21 37 0-5 21-38 5Z"
                fill={paint("case")}
                stroke="currentColor"
                opacity=".6"
              />
            </g>
          )}
          {service === "payments" && deck(-39, 0.83, true)}
          <g transform={`translate(0 ${service === "gateway" ? -23 : -39}) matrix(.92 .45 -.92 .45 0 0)`}>
            <Mark x="-17" y="-17" width="34" height="34" strokeWidth={2.3} color="#ebfbff" />
          </g>
          {service === "gateway" &&
            [-1, 1].map((x) => (
              <g key={x}>
                <path d={`M${x * 35} -26v-24`} stroke="#c0d9f5" strokeWidth="2.5" />
                <circle cx={x * 35} cy="-51" r="3" fill="currentColor" />
                <circle cx={x * 35} cy="-51" r="9" fill={paint("ground")} />
              </g>
            ))}
        </>
      )}
    </svg>
  )
}

export default memo(Hardware)
