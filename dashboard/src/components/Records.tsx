import { useState } from 'react'
import { Braces, CodeXml, Database, FolderTree, ListFilter, Search } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Button } from '@/components/ui/button'
import { actionName, clock, stamp, type Entry } from '@/lib/model'
import { cn } from '@/lib/utils'

export function SeverityTag({ value }: { value: string }) {
  return (
    <Badge variant="outline" className={cn('severity-tag', value)}>
      <i />
      {value}
    </Badge>
  )
}
export function ThreatName({ name }: { name: string }) {
  const Icon =
    name === 'SQL injection'
      ? Database
      : name === 'Cross-site scripting'
        ? CodeXml
        : name === 'Path traversal'
          ? FolderTree
          : Braces
  return (
    <span className="threat-name">
      <span className="threat-icon">
        <Icon size={15} />
      </span>
      {name}
    </span>
  )
}
export function EventTable({
  events,
  incidents,
  onSelect,
}: {
  events: Entry[]
  incidents: boolean
  onSelect: (e: Entry) => void
}) {
  const headers = incidents
    ? ['Threat type', 'Severity', 'Source IP', 'Endpoint', 'Time']
    : ['Method', 'Endpoint', 'Source IP', 'Status', 'Action', 'Time']
  return (
    <Table>
      <TableHeader>
        <TableRow>
          {headers.map((h) => (
            <TableHead key={h}>{h}</TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {events.map((e) => (
          <TableRow key={e.id}>
            {incidents ? (
              <>
                <TableCell>
                  <button className="row-link" onClick={() => onSelect(e)}>
                    <ThreatName name={e.threat} />
                  </button>
                </TableCell>
                <TableCell>
                  <SeverityTag value={e.severity} />
                </TableCell>
                <TableCell className="mono">{e.ip}</TableCell>
                <TableCell className="mono path-cell">{e.path}</TableCell>
              </>
            ) : (
              <>
                <TableCell>
                  <Badge variant="outline" className="method-badge">
                    {e.method}
                  </Badge>
                </TableCell>
                <TableCell>
                  <button className="row-link mono" onClick={() => onSelect(e)}>
                    {e.path}
                  </button>
                </TableCell>
                <TableCell className="mono">{e.ip}</TableCell>
                <TableCell>
                  <span className={cn('code', e.status < 400 && 'success')}>{e.status}</span>
                </TableCell>
                <TableCell>{actionName(e.action)}</TableCell>
              </>
            )}
            <TableCell className="mono time-cell">
              <time dateTime={new Date(e.time).toISOString()} title={stamp(e.time)}>
                {clock(e.time, true)}
              </time>
            </TableCell>
          </TableRow>
        ))}
        {events.length === 0 && (
          <TableRow>
            <TableCell colSpan={headers.length} className="empty-cell">
              {incidents ? 'No matching incidents.' : 'No matching requests.'}
            </TableCell>
          </TableRow>
        )}
      </TableBody>
    </Table>
  )
}

export function Records({
  events,
  incidents,
  onSelect,
}: {
  events: Entry[]
  incidents: boolean
  onSelect: (e: Entry) => void
}) {
  const [query, setQuery] = useState(''),
    [filter, setFilter] = useState('all'),
    [page, setPage] = useState(0)
  const filtered = events.filter(
    (e) =>
      (filter === 'all' || (incidents ? e.severity : e.action) === filter) &&
      [e.ip, e.path, e.method, e.threat, String(e.status)].some((s) =>
        s.toLowerCase().includes(query.toLowerCase()),
      ),
  )
  const actual = Math.min(page, Math.max(0, Math.ceil(filtered.length / 15) - 1))
  const rows = filtered.slice(actual * 15, (actual + 1) * 15)
  const options = incidents
    ? ['low', 'medium', 'high', 'critical']
    : ['allowed', 'blocked', 'rate_limited', 'rejected', 'upstream_error']
  return (
    <section className="panel table-panel">
      <div className="records-toolbar">
        <label className="search-box">
          <Search size={16} />
          <Input
            aria-label="Search records"
            placeholder="Search IP, endpoint or threat…"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setPage(0)
            }}
          />
        </label>
        <label className="select-wrap">
          <ListFilter size={15} />
          <select
            aria-label={incidents ? 'Filter severity' : 'Filter action'}
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value)
              setPage(0)
            }}
          >
            <option value="all">{incidents ? 'All severities' : 'All actions'}</option>
            {options.map((s) => (
              <option key={s} value={s}>
                {incidents ? s : actionName(s)}
              </option>
            ))}
          </select>
        </label>
      </div>
      <EventTable events={rows} incidents={incidents} onSelect={onSelect} />
      <div className="table-footer">
        <span>
          {filtered.length
            ? actual * 15 + 1 + '–' + (actual * 15 + rows.length) + ' of ' + filtered.length
            : '0 records'}{' '}
          · Latest 200
        </span>
        <div>
          <Button size="sm" variant="outline" disabled={!actual} onClick={() => setPage(actual - 1)}>
            Previous
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={(actual + 1) * 15 >= filtered.length}
            onClick={() => setPage(actual + 1)}
          >
            Next
          </Button>
        </div>
      </div>
    </section>
  )
}
