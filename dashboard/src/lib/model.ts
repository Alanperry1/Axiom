export type Span = '1h' | '6h' | '24h'
export type Severity = 'low' | 'medium' | 'high' | 'critical'
export type Page = 'Overview' | 'Live traffic' | 'Incidents' | 'Firewall' | 'Security rules' | 'Settings'
export interface Entry {
  id: number
  time: number
  ip: string
  method: string
  path: string
  status: number
  action: string
  threat: string
  severity: string
  latency_ms: number
}
export interface Bucket {
  time: number
  total: number
  blocked: number
  threats: number
  latency_ms: number
}
export interface Stats extends Bucket {
  series: Bucket[]
  breakdown: { name: string; count: number }[]
}
export interface Rule {
  id: number
  name: string
  severity: Severity
  pattern: string
  enabled: boolean
}
export interface Block {
  ip: string
  reason: string
  created_at: number
  expires_at: number
}
export interface Settings {
  upstream: string
  requests_per_second: number
  burst: number
  block_threshold: number
  window_seconds: number
  block_seconds: number
}
export interface Snapshot {
  stats: Stats
  requests: Entry[]
  incidents: Entry[]
  rules: Rule[]
  blocks: Block[]
  settings: Settings
}
export const durations = { '1h': 3600000, '6h': 21600000, '24h': 86400000 }
export const format = new Intl.NumberFormat()
export const clock = (time: number, seconds = false) =>
  new Date(time).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    second: seconds ? '2-digit' : undefined,
    hourCycle: 'h23',
  })
export const stamp = (time: number) =>
  new Date(time).toLocaleString([], {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  })
export const actionName = (action: string) =>
  ({
    allowed: 'Allowed',
    blocked: 'Blocked',
    rate_limited: 'Rate limited',
    rejected: 'Rejected',
    upstream_error: 'Upstream error',
  })[action] ?? action
