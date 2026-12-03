import { useId, useState } from 'react'
import { Activity, ArrowUpRight, Gauge, Network, ShieldAlert, ShieldBan } from 'lucide-react'
import type { Bucket, Span, Stats } from '@/lib/model'
import { clock, format } from '@/lib/model'
import { cn } from '@/lib/utils'

function line(values: number[], width: number, height: number, max: number, min = 0) {
  const points = values.map((v, i) => [
    (i * width) / Math.max(1, values.length - 1),
    height - ((v - min) / (max - min || 1)) * height,
  ])
  if (!points.length) return ''
  let d = 'M ' + points[0].join(' ')
  for (let i = 1; i < points.length; i++) {
    const [x, y] = points[i],
      [px, py] = points[i - 1]
    const midpoint = (x + px) / 2
    d += ' C ' + [midpoint, py, midpoint, y, x, y].join(' ')
  }
  return d
}

const metrics = [
  { key: 'total', label: 'Total requests', icon: Network, tone: 'indigo' },
  { key: 'blocked', label: 'Blocked requests', icon: ShieldBan, tone: 'coral' },
  { key: 'threats', label: 'Detected threats', icon: ShieldAlert, tone: 'amber' },
  { key: 'latency_ms', label: 'Avg. latency', icon: Gauge, tone: 'teal' },
] as const

export function Metrics({ stats }: { stats: Stats }) {
  const details = {
    total: format.format(stats.total - stats.blocked) + ' passed inspection',
    blocked: ((stats.blocked / (stats.total || 1)) * 100).toFixed(1) + '% of all requests',
    threats: stats.breakdown.length + (stats.breakdown.length === 1 ? ' matching rule' : ' matching rule types'),
    latency_ms: 'Includes upstream time',
  }
  return (
    <div className="metrics">
      {metrics.map(({ key, label, icon: Icon, tone }) => {
        const values = stats.series.map((b) => b[key])
        const d = line(
          values,
          74,
          23,
          Math.max(...values, 0) * 1.03,
          Math.min(...values) * 0.86,
        )
        return (
          <section key={key} className={cn('metric', tone)}>
            <div className="metric-label">
              <span className="metric-icon">
                <Icon size={16} />
              </span>
              {label}
            </div>
            <div className="metric-lower">
              <div className="metric-value">
                {key === 'latency_ms' ? stats[key].toFixed(1) : format.format(stats[key])}
                {key === 'latency_ms' && <small>ms</small>}
              </div>
              <svg aria-hidden="true" viewBox="-1 -2 76 28" className="spark">
                <path d={d} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
              </svg>
            </div>
            <p>{details[key]}</p>
          </section>
        )
      })}
    </div>
  )
}

function ceiling(n: number) {
  if (n < 4) return 4
  const unit = Math.pow(10, Math.floor(Math.log10(n / 4)))
  return Math.ceil(n / (4 * unit)) * 4 * unit
}
export function TrafficChart({ series, span }: { series: Bucket[]; span: Span }) {
  const uid = useId().replaceAll(':', '')
  const [active, setActive] = useState<number | null>(null)
  const allowed = series.map((b) => b.total - b.blocked),
    blocked = series.map((b) => b.blocked)
  const max = ceiling(Math.max(0, ...allowed, ...blocked))
  const w = 620,
    h = 158,
    good = line(allowed, w, h, max),
    bad = line(blocked, w, h, max)
  const point = active !== null ? series[active] : undefined
  return (
    <section className="traffic-panel">
      <div className="chart-header">
        <div>
          <div className="chart-title">
            <span className="chart-symbol">
              <Activity size={16} />
            </span>
            <h2>Traffic activity</h2>
          </div>
          <p>Allowed and blocked requests over time</p>
        </div>
        <div className="chart-legend">
          <span>
            <i className="line-key allowed" />
            Allowed
          </span>
          <span>
            <i className="line-key blocked" />
            Blocked
          </span>
        </div>
      </div>
      <div className="graph-unit">
        Requests / {span === '24h' ? '30 min' : span === '6h' ? '7.5 min' : '75 sec'}
      </div>
      <div className="graph">
        <div className="y-axis">
          {[1, 0.75, 0.5, 0.25, 0].map((n) => (
            <span key={n}>{format.format(max * n)}</span>
          ))}
        </div>
        <div
          className="plot"
          tabIndex={0}
          role="group"
          aria-label="Traffic chart. Use left and right arrow keys to inspect intervals."
          onPointerMove={(e) => {
            const rect = e.currentTarget.getBoundingClientRect()
            setActive(
              Math.max(
                0,
                Math.min(
                  series.length - 1,
                  Math.round(((e.clientX - rect.left) / rect.width) * (series.length - 1)),
                ),
              ),
            )
          }}
          onPointerLeave={() => setActive(null)}
          onBlur={() => setActive(null)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
              e.preventDefault()
              setActive((i) =>
                Math.max(0, Math.min(series.length - 1, (i ?? 0) + (e.key === 'ArrowRight' ? 1 : -1))),
              )
            }
          }}
        >
          <svg
            viewBox={'0 0 ' + w + ' ' + h}
            preserveAspectRatio="none"
            role="img"
            aria-label="Allowed and blocked request volume"
          >
            <defs>
              <linearGradient id={uid} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#5fe0cd" stopOpacity=".30" />
                <stop offset="100%" stopColor="#5fe0cd" stopOpacity=".015" />
              </linearGradient>
            </defs>
            {[0, 0.25, 0.5, 0.75, 1].map((t) => (
              <line
                key={t}
                x1={0}
                x2={w}
                y1={t * h}
                y2={t * h}
                stroke="#424961"
                strokeDasharray="3 5"
                vectorEffect="non-scaling-stroke"
              />
            ))}
            <path d={good + ' L ' + w + ' ' + h + ' L 0 ' + h + ' Z'} fill={'url(#' + uid + ')'} />
            <path d={good} className="allowed-path" />
            <path d={bad} className="blocked-path" />
            {point && active !== null && (
              <line
                x1={(active * w) / (series.length - 1)}
                x2={(active * w) / (series.length - 1)}
                y1="0"
                y2={h}
                stroke="#bfcce0"
                strokeDasharray="3 4"
              />
            )}
          </svg>
          {point && (
            <div role="status" className={cn('graph-tip', active !== null && active > 23 && 'tip-left')}>
              <b>{clock(point.time)}</b>
              <span>{format.format(point.total - point.blocked)} allowed</span>
              <span>{format.format(point.blocked)} blocked</span>
            </div>
          )}
          <div className="x-axis">
            {[0, 0.25, 0.5, 0.75, 1].map((n) => (
              <span key={n}>{clock(series[Math.round(n * (series.length - 1))].time)}</span>
            ))}
          </div>
        </div>
      </div>
    </section>
  )
}

const colors = ['#7264e8', '#31abac', '#efa956', '#7487ad', '#cc7a9a']
export function Breakdown({ stats }: { stats: Stats }) {
  const list =
    stats.breakdown.length > 4
      ? [
          ...stats.breakdown.slice(0, 4),
          { name: 'Other rules', count: stats.breakdown.slice(4).reduce((sum, r) => sum + r.count, 0) },
        ]
      : stats.breakdown
  let cumulative = 0
  return (
    <section className="panel breakdown">
      <div>
        <h2>Threat breakdown</h2>
        <p className="section-note">Incidents by detection rule</p>
      </div>
      <div className="ring-layout">
        <svg viewBox="0 0 120 120" role="img" aria-label={stats.threats + ' detected threats'}>
          <circle cx="60" cy="60" r="49" fill="none" stroke="#edeff5" strokeWidth="13" />
          {list.map((row, i) => {
            const fraction = (row.count / stats.threats) * 100,
              offset = -cumulative
            cumulative += fraction
            return (
              <circle
                key={row.name}
                cx="60"
                cy="60"
                r="49"
                fill="none"
                pathLength="100"
                stroke={colors[i]}
                strokeWidth="13"
                strokeDasharray={Math.max(0, fraction - (list.length > 1 ? 1.2 : 0)) + ' 100'}
                strokeDashoffset={offset}
                transform="rotate(-90 60 60)"
              />
            )
          })}
        </svg>
        <div className="ring-center">
          <b>{format.format(stats.threats)}</b>
          <span>Total threats</span>
        </div>
      </div>
      <div className="breakdown-list">
        {list.length ? (
          list.map((r, i) => (
            <div key={r.name}>
              <span className="dot" style={{ background: colors[i] }} />
              <span>{r.name}</span>
              <b>{Math.round((r.count / stats.threats) * 100)}%</b>
            </div>
          ))
        ) : (
          <p className="section-note">No rule matches in this period.</p>
        )}
      </div>
    </section>
  )
}

export function AllLink({ onClick }: { onClick: () => void }) {
  return (
    <button className="all-link" onClick={onClick}>
      View incidents <ArrowUpRight size={15} />
    </button>
  )
}
