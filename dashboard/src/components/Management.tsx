import { useState, type FormEvent, type ReactNode } from 'react'
import { KeyRound, Pencil, Plus, ShieldBan, SwitchCamera, Trash2 } from 'lucide-react'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { SeverityTag, ThreatName } from './Records'
import { api } from '@/lib/gateway'
import { stamp, type Block, type Rule, type Settings } from '@/lib/model'

export function Modal({
  title,
  description,
  close,
  children,
}: {
  title: string
  description: string
  close: () => void
  children: ReactNode
}) {
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}

function useSubmit() {
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  function submit(fn: () => Promise<void>) {
    return async (e: FormEvent) => {
      e.preventDefault()
      setError('')
      setBusy(true)
      try {
        await fn()
      } catch (ex) {
        setError((ex as Error).message)
      } finally {
        setBusy(false)
      }
    }
  }
  return {
    error: error && (
      <p role="alert" className="form-error">
        {error}
      </p>
    ),
    busy,
    submit,
  }
}

export function Connect({ close, connect }: { close: () => void; connect: (key: string) => void }) {
  const [key, setKey] = useState('')
  const { error, busy, submit } = useSubmit()
  return (
    <Modal
      title="Connect gateway"
      description="Use the management API key for your local Axiom instance."
      close={close}
    >
      <form
        onSubmit={submit(async () => {
          await api(key.trim(), 'settings')
          connect(key.trim())
          close()
        })}
      >
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="api-key">API key</FieldLabel>
            <Input
              id="api-key"
              type="password"
              autoComplete="off"
              value={key}
              onChange={(e) => setKey(e.target.value)}
              required
              placeholder="Enter your management key"
            />
            <p className="field-help">
              The gateway prints the key file location at startup. If you set AXIOM_API_KEY, enter that value.
            </p>
          </Field>
          {error}
          <Button disabled={busy} type="submit">
            <KeyRound data-icon="inline-start" />
            {busy ? 'Connecting…' : 'Connect gateway'}
          </Button>
        </FieldGroup>
      </form>
    </Modal>
  )
}

export function BlockForm({
  access,
  close,
  done,
}: {
  access: string
  close: () => void
  done: (s: string) => void
}) {
  const { error, busy, submit } = useSubmit()
  return (
    <Modal
      title="Block IP address"
      description="Block incoming requests from this source at the proxy."
      close={close}
    >
      <form
        onSubmit={(e) => {
          const f = new FormData(e.currentTarget)
          void submit(async () => {
            await api(access, 'blocked-ips', 'POST', {
              ip: f.get('ip'),
              reason: f.get('reason'),
              duration_seconds: Number(f.get('duration')),
            })
            done('IP address blocked.')
            close()
          })(e)
        }}
      >
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="ip">IP address</FieldLabel>
            <Input id="ip" name="ip" placeholder="192.0.2.10" required />
          </Field>
          <Field>
            <FieldLabel htmlFor="reason">Reason</FieldLabel>
            <Input id="reason" name="reason" maxLength={160} placeholder="Manual block" />
          </Field>
          <Field>
            <FieldLabel htmlFor="duration">Duration</FieldLabel>
            <select id="duration" name="duration" className="form-select" defaultValue="300">
              <option value="300">5 minutes</option>
              <option value="3600">1 hour</option>
              <option value="86400">24 hours</option>
              <option value="0">Until unblocked</option>
            </select>
          </Field>
          {error}
          <Button disabled={busy} type="submit">
            <ShieldBan data-icon="inline-start" />
            Block IP address
          </Button>
        </FieldGroup>
      </form>
    </Modal>
  )
}
export function RuleForm({
  access,
  rule,
  close,
  done,
}: {
  access: string
  rule?: Rule
  close: () => void
  done: (s: string) => void
}) {
  const { error, busy, submit } = useSubmit()
  return (
    <Modal
      title={rule ? 'Edit security rule' : 'Create security rule'}
      description="A matching request is blocked and recorded as an incident."
      close={close}
    >
      <form
        onSubmit={(e) => {
          const f = new FormData(e.currentTarget)
          void submit(async () => {
            await api(access, rule ? 'rules/' + rule.id : 'rules', rule ? 'PUT' : 'POST', {
              name: f.get('name'),
              pattern: f.get('pattern'),
              severity: f.get('severity'),
              enabled: f.get('enabled') === 'on',
            })
            done('Security rule saved.')
            close()
          })(e)
        }}
      >
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="rule-name">Rule name</FieldLabel>
            <Input id="rule-name" name="name" defaultValue={rule?.name} maxLength={80} required />
          </Field>
          <Field>
            <FieldLabel htmlFor="pattern">Go regular expression</FieldLabel>
            <Input
              className="mono"
              id="pattern"
              name="pattern"
              defaultValue={rule?.pattern}
              required
              maxLength={2048}
              placeholder="MY_TEST_MARKER"
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="severity">Severity</FieldLabel>
            <select
              className="form-select"
              id="severity"
              name="severity"
              defaultValue={rule?.severity ?? 'medium'}
            >
              {['low', 'medium', 'high', 'critical'].map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </Field>
          <label className="check-label">
            <input type="checkbox" name="enabled" defaultChecked={rule?.enabled ?? true} /> Enable rule
          </label>
          {error}
          <Button disabled={busy} type="submit">
            Save rule
          </Button>
        </FieldGroup>
      </form>
    </Modal>
  )
}
type Guard = (action: () => void) => void
export function Firewall({
  blocks,
  block,
  unblock,
}: {
  blocks: Block[]
  block: () => void
  unblock: (b: Block) => void
}) {
  return (
    <section className="panel table-panel">
      <div className="panel-top">
        <div>
          <h2>Blocked IP addresses</h2>
          <p className="section-note">Active manual and automatic blocks</p>
        </div>
        <Button onClick={block}>
          <Plus data-icon="inline-start" />
          Block IP
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            {['Source IP', 'Reason', 'Blocked at', 'Expires', ''].map((h) => (
              <TableHead key={h}>{h}</TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {blocks.map((b) => (
            <TableRow key={b.ip}>
              <TableCell className="mono">{b.ip}</TableCell>
              <TableCell>{b.reason}</TableCell>
              <TableCell>{stamp(b.created_at)}</TableCell>
              <TableCell>{b.expires_at ? stamp(b.expires_at) : 'Until unblocked'}</TableCell>
              <TableCell>
                <Button size="sm" variant="outline" onClick={() => unblock(b)}>
                  Unblock
                </Button>
              </TableCell>
            </TableRow>
          ))}
          {!blocks.length && (
            <TableRow>
              <TableCell className="empty-cell" colSpan={5}>
                No IP addresses are currently blocked.
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </section>
  )
}
export function Rules({
  rules,
  edit,
  toggle,
  remove,
}: {
  rules: Rule[]
  edit: (r?: Rule) => void
  toggle: (r: Rule) => void
  remove: (r: Rule) => void
}) {
  return (
    <section className="panel table-panel">
      <div className="panel-top">
        <div>
          <h2>Detection rules</h2>
          <p className="section-note">
            {rules.filter((r) => r.enabled).length} of {rules.length} rules enabled
          </p>
        </div>
        <Button onClick={() => edit()}>
          <Plus data-icon="inline-start" />
          Create rule
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            {['Rule name', 'Severity', 'Status', 'Actions'].map((h) => (
              <TableHead key={h}>{h}</TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rules.map((r) => (
            <TableRow key={r.id}>
              <TableCell>
                <ThreatName name={r.name} />
              </TableCell>
              <TableCell>
                <SeverityTag value={r.severity} />
              </TableCell>
              <TableCell>
                <button
                  className="toggle-control"
                  role="switch"
                  aria-label={'Enable ' + r.name}
                  aria-checked={r.enabled}
                  onClick={() => toggle(r)}
                >
                  <i />
                  <span>{r.enabled ? 'Enabled' : 'Disabled'}</span>
                </button>
              </TableCell>
              <TableCell>
                <div className="actions">
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    aria-label={'Edit ' + r.name}
                    onClick={() => edit(r)}
                  >
                    <Pencil />
                  </Button>
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    aria-label={'Delete ' + r.name}
                    onClick={() => remove(r)}
                  >
                    <Trash2 />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          ))}
          {!rules.length && (
            <TableRow>
              <TableCell colSpan={4} className="empty-cell">
                Create a rule to start detecting threats.
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </section>
  )
}
const fields = [
  ['requests_per_second', 'Requests per second', 0.001, 100000, 'any'],
  ['burst', 'Burst capacity', 1, 100000, 1],
  ['block_threshold', 'Strikes before blocking', 1, 10000, 1],
  ['window_seconds', 'Strike window (seconds)', 1, 86400, 1],
  ['block_seconds', 'Block duration (seconds)', 1, 604800, 1],
] as const
export function SettingsForm({
  settings,
  access,
  guard,
  done,
}: {
  settings: Settings
  access: string
  guard: Guard
  done: (s: string) => void
}) {
  const { error, busy, submit } = useSubmit()
  return (
    <form
      className="panel settings-form"
      onSubmit={(e) => {
        const f = new FormData(e.currentTarget)
        e.preventDefault()
        guard(() => {
          void submit(async () => {
            const c = { ...settings, upstream: String(f.get('upstream')) }
            for (const [name] of fields) c[name] = Number(f.get(name))
            await api(access, 'settings', 'PUT', c)
            done('Gateway settings saved.')
          })(e)
        })
      }}
    >
      <div className="settings-heading">
        <SwitchCamera size={20} />
        <div>
          <h2>Gateway configuration</h2>
          <p className="section-note">Changes apply to new requests immediately.</p>
        </div>
      </div>
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="upstream">Upstream API URL</FieldLabel>
          <Input
            id="upstream"
            name="upstream"
            type="url"
            defaultValue={settings.upstream}
            required
            readOnly={!access}
          />
        </Field>
        <div className="settings-grid">
          {fields.map(([name, label, min, max, step]) => (
            <Field key={name}>
              <FieldLabel htmlFor={name}>{label}</FieldLabel>
              <Input
                id={name}
                name={name}
                type="number"
                step={step}
                min={min}
                max={max}
                defaultValue={settings[name]}
                required
                readOnly={!access}
              />
            </Field>
          ))}
        </div>
        {error}
        <div>
          <Button type="submit" disabled={busy}>
            {access ? 'Save changes' : 'Connect to edit settings'}
          </Button>
        </div>
      </FieldGroup>
    </form>
  )
}
