import { useEffect, useMemo, useState } from 'react'
import {
  Activity,
  ArrowRight,
  Box,
  CalendarDays,
  Check,
  ChevronDown,
  ChevronRight,
  CircleHelp,
  Clock3,
  FlaskConical,
  Gauge,
  LayoutDashboard,
  Menu,
  Network,
  PanelLeft,
  PlugZap,
  Radio,
  Server,
  Settings2,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Terminal,
  X,
} from 'lucide-react'
import { Button } from '@/components/ui/button'
import { AllLink, Breakdown, Metrics, TrafficChart } from '@/components/Overview'
import { EventTable, Records, SeverityTag } from '@/components/Records'
import { BlockForm, Connect, Firewall, Modal, RuleForm, Rules, SettingsForm } from '@/components/Management'
import { api, useGateway } from '@/lib/gateway'
import { actionName, stamp, type Block, type Entry, type Page, type Rule, type Span } from '@/lib/model'
import { sampleHistory, sampleView, simulateSample } from '@/lib/sample'
import { cn } from '@/lib/utils'

const groups = [
  {
    label: 'Monitor',
    pages: [
      { name: 'Overview', icon: LayoutDashboard },
      { name: 'Live traffic', icon: Activity },
      { name: 'Incidents', icon: ShieldAlert },
    ],
  },
  {
    label: 'Manage',
    pages: [
      { name: 'Firewall', icon: ShieldCheck },
      { name: 'Security rules', icon: SlidersHorizontal },
      { name: 'Settings', icon: Settings2 },
    ],
  },
] as const
const titles: Record<Page, [string, string]> = {
  Overview: ['Security overview', 'Traffic, threats, and gateway performance at a glance.'],
  'Live traffic': ['Live traffic', 'Inspect incoming requests and their gateway responses.'],
  Incidents: ['Security incidents', 'Investigate rule matches and the requests that triggered them.'],
  Firewall: ['Firewall', 'Manage the IP addresses blocked by your gateway.'],
  'Security rules': ['Security rules', 'Configure the patterns used to detect and block threats.'],
  Settings: ['Settings', 'Set the upstream destination, rate limits, and blocking thresholds.'],
}
const slug = (p: string) => p.toLowerCase().replaceAll(' ', '-')
function hashPage(): Page {
  return (
    groups.flatMap((g) => [...g.pages]).find((p) => slug(p.name) === location.hash.slice(1))?.name ??
    'Overview'
  )
}
type DialogState =
  | { kind: 'connect' | 'connection' | 'simulation' | 'block' | 'help' }
  | { kind: 'rule'; rule?: Rule }
  | { kind: 'event'; entry: Entry }
  | { kind: 'delete'; rule: Rule }
  | { kind: 'unblock'; block: Block }

export default function App() {
  const [page, setPage] = useState<Page>(hashPage),
    [mobile, setMobile] = useState(false)
  const [key, setKey] = useState(() => sessionStorage.getItem('axiom.management.v1') ?? '')
  const [span, setSpan] = useState<Span>('24h'),
    [modal, setModal] = useState<DialogState | null>(null)
  const [sampleTime, setSampleTime] = useState(Date.now)
  const [history, setHistory] = useState(() => (key ? [] : sampleHistory(sampleTime)))
  const live = useGateway(key, span)
  const sample = useMemo(
    () => (!key ? sampleView(history, span, sampleTime) : undefined),
    [history, span, sampleTime, key],
  )
  const data = key ? live.value : sample
  const [notice, setNotice] = useState(''),
    [failure, setFailure] = useState(''),
    [busy, setBusy] = useState(false)
  useEffect(() => {
    const change = () => {
      setPage(hashPage())
      setMobile(false)
      window.scrollTo(0, 0)
    }
    window.addEventListener('hashchange', change)
    return () => window.removeEventListener('hashchange', change)
  }, [])
  useEffect(() => {
    if (!notice) return
    const t = setTimeout(() => setNotice(''), 4500)
    return () => clearTimeout(t)
  }, [notice])
  useEffect(() => {
    if (!mobile) return
    const escape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMobile(false)
    }
    window.addEventListener('keydown', escape)
    return () => window.removeEventListener('keydown', escape)
  }, [mobile])
  function navigate(next: Page) {
    location.hash = slug(next)
    setPage(next)
    setMobile(false)
  }
  function open(dialog: DialogState) {
    setFailure('')
    setModal(dialog)
  }
  function guard(action: () => void) {
    if (key) action()
    else open({ kind: 'connect' })
  }
  function connect(value: string) {
    sessionStorage.setItem('axiom.management.v1', value)
    setKey(value)
    setNotice('Connected to the local gateway.')
  }
  function disconnect() {
    sessionStorage.removeItem('axiom.management.v1')
    setKey('')
    const time = Date.now()
    setSampleTime(time)
    setHistory(sampleHistory(time))
    setModal(null)
    setNotice('Switched to sample data.')
  }
  function close() {
    if (!busy) setModal(null)
  }
  async function act(fn: () => Promise<void>) {
    setBusy(true)
    setFailure('')
    try {
      await fn()
      setModal(null)
    } catch (e) {
      setFailure((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  async function simulate() {
    if (!key) {
      const now = Date.now()
      setSampleTime(now)
      setHistory((h) => simulateSample(h, now))
      setNotice('Sample simulation complete. 7 requests, 4 blocked.')
      return
    }
    const r = await api<{ sent: number; blocked: number }>(key, 'simulate', 'POST')
    setNotice('Simulation complete. ' + r.sent + ' requests, ' + r.blocked + ' blocked.')
  }
  const status = key ? (live.connected ? 'Live gateway' : 'Reconnecting') : 'Sample data'
  const selected = (e: Entry) => open({ kind: 'event', entry: e })
  return (
    <div className="shell">
      {mobile && (
        <button className="mobile-shade" aria-label="Close navigation" onClick={() => setMobile(false)} />
      )}
      <aside className={cn('sidebar', mobile && 'sidebar-open')}>
        <a className="brand" href="#overview" onClick={() => setMobile(false)} aria-label="Axiom overview">
          <img src="/axiom.svg" alt="" width="37" height="37" />
          <span>Axiom</span>
        </a>
        <div className="workspace-label">
          <span className="workspace-icon">
            <Network size={17} />
          </span>
          <span>
            Local workspace<small>API security gateway</small>
          </span>
        </div>
        <nav aria-label="Main navigation">
          {groups.map((g) => (
            <div className="nav-group" key={g.label}>
              <p>{g.label}</p>
              {g.pages.map(({ name, icon: Icon }) => (
                <a
                  key={name}
                  href={'#' + slug(name)}
                  aria-current={page === name ? 'page' : undefined}
                  className={cn('nav-item', page === name && 'active')}
                  onClick={() => setMobile(false)}
                >
                  <Icon size={18} />
                  <span>{name}</span>
                </a>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <button className="guide-link" onClick={() => open({ kind: 'help' })}>
            <CircleHelp size={17} />
            Quick guide
          </button>
          <button className="connection-card" onClick={() => open({ kind: key ? 'connection' : 'connect' })}>
            <span className="node-icon">
              <Server size={18} />
            </span>
            <span>
              {key ? 'Local gateway' : 'Connect gateway'}
              <small>{key ? 'Manage connection' : 'Use live data'}</small>
            </span>
            <ChevronRight size={15} />
          </button>
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <div className="crumbs">
            <button
              className="menu-trigger"
              aria-label="Open navigation"
              aria-expanded={mobile}
              onClick={() => setMobile(!mobile)}
            >
              <Menu size={21} />
            </button>
            <PanelLeft className="crumb-icon" size={17} />
            <span>Workspace</span>
            <ChevronRight size={13} />
            <b>{page}</b>
          </div>
          <div className="header-right">
            <span className="header-date">
              <CalendarDays size={15} />
              {new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', year: 'numeric' }).format(
                new Date(),
              )}
            </span>
            <button
              className={cn('source-pill', key && live.connected && 'source-live')}
              onClick={() => open({ kind: key ? 'connection' : 'connect' })}
            >
              <i />
              {status}
            </button>
          </div>
        </header>
        <main>
          <div className="page-heading">
            <div>
              <h1>{titles[page][0]}</h1>
              <p>{titles[page][1]}</p>
            </div>
            {page === 'Overview' && (
              <div className="heading-actions">
                <label className="select-wrap range">
                  <Clock3 size={15} />
                  <select
                    aria-label="Reporting period"
                    value={span}
                    onChange={(e) => setSpan(e.target.value as Span)}
                  >
                    <option value="1h">Last hour</option>
                    <option value="6h">Last 6 hours</option>
                    <option value="24h">Last 24 hours</option>
                  </select>
                  <ChevronDown size={13} />
                </label>
                <Button onClick={() => open({ kind: 'simulation' })}>
                  <FlaskConical data-icon="inline-start" />
                  Run simulation
                </Button>
              </div>
            )}
          </div>
          {key && live.problem && (
            <div role="alert" className="error-banner">
              {live.problem} <button onClick={() => open({ kind: 'connection' })}>Manage connection</button>
            </div>
          )}
          {!data ? (
            <section className="panel loading-state">
              <Radio size={23} />
              <h2>Connecting to gateway</h2>
              <p>Waiting for an authenticated snapshot.</p>
              <Button variant="outline" onClick={() => open({ kind: 'connection' })}>
                Manage connection
              </Button>
            </section>
          ) : (
            <>
              {page === 'Overview' && (
                <>
                  <Metrics stats={data.stats} />
                  <div className="chart-grid">
                    <TrafficChart series={data.stats.series} span={span} />
                    <Breakdown stats={data.stats} />
                  </div>
                  <section className="panel table-panel">
                    <div className="panel-top">
                      <div>
                        <h2>Recent incidents</h2>
                        <p className="section-note">Latest threats detected by the gateway</p>
                      </div>
                      <AllLink onClick={() => navigate('Incidents')} />
                    </div>
                    <EventTable events={data.incidents.slice(0, 5)} incidents onSelect={selected} />
                  </section>
                </>
              )}
              {(page === 'Live traffic' || page === 'Incidents') && (
                <Records
                  key={page}
                  incidents={page === 'Incidents'}
                  events={page === 'Incidents' ? data.incidents : data.requests}
                  onSelect={selected}
                />
              )}
              {page === 'Firewall' && (
                <Firewall
                  blocks={data.blocks}
                  block={() => guard(() => open({ kind: 'block' }))}
                  unblock={(b) => guard(() => open({ kind: 'unblock', block: b }))}
                />
              )}
              {page === 'Security rules' && (
                <Rules
                  rules={data.rules}
                  edit={(r) => guard(() => open({ kind: 'rule', rule: r }))}
                  remove={(r) => guard(() => open({ kind: 'delete', rule: r }))}
                  toggle={(r) =>
                    guard(() => {
                      void api(key, 'rules/' + r.id, 'PUT', { ...r, enabled: !r.enabled })
                        .then(() => setNotice(r.name + (r.enabled ? ' disabled.' : ' enabled.')))
                        .catch((e) => setNotice(e.message))
                    })
                  }
                />
              )}
              {page === 'Settings' && (
                <SettingsForm
                  key={JSON.stringify(data.settings) + Boolean(key)}
                  settings={data.settings}
                  access={key}
                  guard={guard}
                  done={setNotice}
                />
              )}
            </>
          )}
          <footer className="content-footer">
            <span>
              <ShieldCheck size={13} /> Axiom security gateway
            </span>
            <span>v0.1.0</span>
          </footer>
        </main>
      </div>
      {notice && (
        <div className="toast" role="status">
          <Check size={17} />
          {notice}
          <button aria-label="Dismiss notification" onClick={() => setNotice('')}>
            <X size={14} />
          </button>
        </div>
      )}
      {modal?.kind === 'connect' && <Connect connect={connect} close={close} />}
      {modal?.kind === 'block' && <BlockForm access={key} close={close} done={setNotice} />}
      {modal?.kind === 'rule' && <RuleForm access={key} rule={modal.rule} close={close} done={setNotice} />}
      {modal?.kind === 'connection' && (
        <Modal
          title="Gateway connection"
          description="This tab uses your management API key to read and update the local gateway."
          close={close}
        >
          <div className="dialog-facts">
            <span>Event stream</span>
            <b>{live.connected ? 'Connected' : 'Reconnecting'}</b>
          </div>
          <div className="dialog-actions">
            <Button variant="outline" onClick={disconnect}>
              Use sample data
            </Button>
            <Button onClick={() => open({ kind: 'connect' })}>
              <PlugZap data-icon="inline-start" />
              Change key
            </Button>
          </div>
        </Modal>
      )}
      {modal?.kind === 'simulation' && (
        <Modal
          title={key ? 'Run local simulation' : 'Run sample simulation'}
          description={
            key
              ? 'Send seven fixture requests through the local proxy to the demo API. The default threshold temporarily blocks the simulation source, which can also be your loopback IP.'
              : 'Add seven sample requests to this preview, including three inert rule matches and one follow-up block.'
          }
          close={close}
        >
          <div className="fixture-list">
            {[
              ['3', 'Allowed requests'],
              ['3', 'Detection fixtures'],
              ['1', 'Follow-up request'],
            ].map(([n, s]) => (
              <span key={s}>
                <b>{n}</b>
                {s}
              </span>
            ))}
          </div>
          {failure && (
            <p role="alert" className="form-error">
              {failure}
            </p>
          )}
          <div className="dialog-actions">
            <Button variant="outline" disabled={busy} onClick={close}>
              Cancel
            </Button>
            <Button disabled={busy} onClick={() => act(simulate)}>
              <FlaskConical data-icon="inline-start" />
              {busy ? 'Running…' : 'Run simulation'}
            </Button>
          </div>
        </Modal>
      )}
      {(modal?.kind === 'unblock' || modal?.kind === 'delete') && (
        <Modal
          title={modal.kind === 'unblock' ? 'Unblock IP address?' : 'Delete security rule?'}
          description={
            modal.kind === 'unblock'
              ? 'Requests from ' + modal.block.ip + ' will be inspected normally again.'
              : 'Remove “' +
                modal.rule.name +
                '” from the detection engine. Historical incidents will remain available.'
          }
          close={close}
        >
          {failure && (
            <p role="alert" className="form-error">
              {failure}
            </p>
          )}
          <div className="dialog-actions">
            <Button variant="outline" disabled={busy} onClick={close}>
              Cancel
            </Button>
            <Button
              variant="destructive"
              disabled={busy}
              onClick={() =>
                act(async () => {
                  await api(
                    key,
                    modal.kind === 'unblock'
                      ? 'blocked-ips/' + encodeURIComponent(modal.block.ip)
                      : 'rules/' + modal.rule.id,
                    'DELETE',
                  )
                  setNotice(modal.kind === 'unblock' ? 'IP address unblocked.' : 'Security rule deleted.')
                })
              }
            >
              {modal.kind === 'unblock' ? 'Unblock IP' : 'Delete rule'}
            </Button>
          </div>
        </Modal>
      )}
      {modal?.kind === 'event' && (
        <Modal
          title={modal.entry.threat || 'Request details'}
          description={'Request #' + modal.entry.id + ' · ' + stamp(modal.entry.time)}
          close={close}
        >
          <dl className="detail-list">
            {[
              ['Source IP', modal.entry.ip],
              ['Endpoint', modal.entry.method + ' ' + modal.entry.path],
              ['Status', String(modal.entry.status)],
              ['Mitigation', actionName(modal.entry.action)],
              ['Latency', modal.entry.latency_ms.toFixed(2) + ' ms'],
            ].map(([k, v]) => (
              <div key={k}>
                <dt>{k}</dt>
                <dd>{v}</dd>
              </div>
            ))}
            {modal.entry.severity && (
              <div>
                <dt>Severity</dt>
                <dd>
                  <SeverityTag value={modal.entry.severity} />
                </dd>
              </div>
            )}
          </dl>
        </Modal>
      )}
      {modal?.kind === 'help' && (
        <Modal
          title="Local gateway quick guide"
          description="Connect this console to your Axiom gateway and inspect a local demo request."
          close={close}
        >
          <ol className="guide-steps">
            <li>
              <Terminal />
              <div>
                Start the demo upstream<code>make demo</code>
              </div>
            </li>
            <li>
              <Box />
              <div>
                Start the gateway in another terminal<code>make run</code>
              </div>
            </li>
            <li>
              <Gauge />
              <div>Connect with the API key from the file shown at startup, then run a simulation.</div>
            </li>
          </ol>
          <Button onClick={() => open({ kind: key ? 'connection' : 'connect' })}>
            {key ? 'Manage connection' : 'Connect gateway'}
            <ArrowRight data-icon="inline-end" />
          </Button>
        </Modal>
      )}
    </div>
  )
}
