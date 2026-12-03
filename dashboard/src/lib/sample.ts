import { durations, type Entry, type Rule, type Snapshot, type Span } from './model'

const names = ['SQL injection', 'Cross-site scripting', 'Path traversal']
const endpoints = ['/v1/search', '/v1/comments', '/v1/files']
const rules: Rule[] = names.map((name, i) => ({
  id: i + 1,
  name,
  severity: i === 2 ? 'medium' : 'high',
  enabled: true,
  pattern: ['AXIOM_FIXTURE_SQLI', 'AXIOM_FIXTURE_XSS', 'AXIOM_FIXTURE_PATH'][i],
}))
const addresses = ['192.0.2.84', '198.51.100.23', '203.0.113.56', '192.0.2.107', '203.0.113.18']
const profiles = [
  160, 175, 142, 143, 197, 204, 188, 237, 210, 224, 254, 243, 205, 238, 270, 317, 363, 330, 285, 294, 271,
  318, 301, 282, 342, 395, 354, 365, 329, 286, 311, 347, 316, 379, 414, 370, 328, 336, 298, 316, 291, 354,
  321, 282, 322, 370, 341, 366,
]

function entry(id: number, time: number, kind: number, limited = false): Entry {
  const threat = kind >= 0
  return {
    id,
    time,
    ip: addresses[id % addresses.length],
    method: kind === 1 || id % 7 === 0 ? 'POST' : 'GET',
    path: threat ? endpoints[kind] : ['/v1/catalog', '/v1/orders', '/v1/status'][id % 3],
    status: threat ? 403 : limited ? 429 : 200,
    action: threat ? 'blocked' : limited ? 'rate_limited' : 'allowed',
    threat: threat ? names[kind] : '',
    severity: threat ? rules[kind].severity : '',
    latency_ms: threat || limited ? 0.6 + (id % 4) / 10 : 6 + (id % 14),
  }
}

export function sampleHistory(now: number): Entry[] {
  const events: Entry[] = []
  let seed = 79
  function random() {
    seed = (1664525 * seed + 1013904223) >>> 0
    return seed / 4294967296
  }
  for (let bin = 0; bin < 48; bin++) {
    const count = profiles[bin]
    for (let i = 0; i < count; i++) {
      const choice = random()
      const kind = choice < 0.011 ? 0 : choice < 0.018 ? 1 : choice < 0.022 ? 2 : -1
      const time = now - durations['24h'] + ((bin + i / count) * durations['24h']) / 48
      events.push(entry(events.length + 1, time, kind, choice > 0.982))
    }
  }
  return events
}

export function simulateSample(events: Entry[], now: number) {
  const next = [-1, -1, -1, 0, 1, 2, -1].map((kind, i) => entry(events.length + i + 1, now - 6 + i, kind))
  next[6] = { ...next[6], action: 'blocked', status: 403 }
  return [...events, ...next]
}

export function sampleView(events: Entry[], span: Span, now: number): Snapshot {
  const recent = events.filter((e) => e.time >= now - durations[span])
  const series = Array.from({ length: 48 }, (_, i) => ({
    time: now - durations[span] + (i * durations[span]) / 48,
    total: 0,
    blocked: 0,
    threats: 0,
    latency_ms: 0,
  }))
  const counts = new Map<string, number>()
  let blocked = 0,
    latency = 0,
    threats = 0
  for (const e of recent) {
    const index = Math.max(0, Math.min(47, Math.floor(((e.time - series[0].time) / durations[span]) * 48)))
    const b = series[index]
    b.total++
    b.latency_ms += e.latency_ms
    latency += e.latency_ms
    if (e.action !== 'allowed') {
      blocked++
      b.blocked++
    }
    if (e.threat) {
      threats++
      b.threats++
      counts.set(e.threat, 1 + (counts.get(e.threat) ?? 0))
    }
  }
  for (const b of series) if (b.total) b.latency_ms /= b.total
  return {
    stats: {
      time: now,
      total: recent.length,
      blocked,
      threats,
      latency_ms: latency / (recent.length || 1),
      series,
      breakdown: [...counts].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count),
    },
    requests: events.slice(-200).reverse(),
    incidents: events
      .filter((e) => e.threat)
      .slice(-200)
      .reverse(),
    rules,
    settings: {
      upstream: 'http://127.0.0.1:8081',
      requests_per_second: 25,
      burst: 50,
      block_threshold: 3,
      window_seconds: 60,
      block_seconds: 300,
    },
    blocks: addresses
      .slice(0, 3)
      .map((ip, i) => ({
        ip,
        reason: i ? 'Automatic threshold' : 'Manual block',
        created_at: now - (i + 1) * 45000,
        expires_at: i ? now + 180000 : 0,
      })),
  }
}
