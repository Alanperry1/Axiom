import { useEffect, useState } from 'react'
import type { Snapshot, Span } from './model'

export async function api<T>(
  key: string,
  path: string,
  method = 'GET',
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch('/api/' + path, {
    method,
    signal,
    headers: { 'X-API-Key': key, ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  })
  if (!response.ok) {
    const error = await response.json().catch(() => null)
    throw new Error(error?.error ?? 'Cannot reach the gateway (' + response.status + ').')
  }
  if (response.status === 204) return undefined as T
  if (!response.headers.get('content-type')?.includes('application/json'))
    throw new Error('Start the gateway and check the management connection.')
  return response.json()
}

export async function snapshot(key: string, span: Span, signal?: AbortSignal): Promise<Snapshot> {
  const get = <K extends keyof Snapshot>(path: string) =>
    api<Snapshot[K]>(key, path, 'GET', undefined, signal)
  const [stats, requests, incidents, blocks, rules, settings] = await Promise.all([
    get<'stats'>('stats?range=' + span),
    get<'requests'>('requests?limit=200'),
    get<'incidents'>('incidents?limit=200'),
    get<'blocks'>('blocked-ips'),
    get<'rules'>('rules'),
    get<'settings'>('settings'),
  ])
  return { stats, requests, incidents, blocks, rules, settings }
}

// Stream invalidations use an authenticated fetch so the key stays out of the URL.
export function useGateway(key: string, span: Span) {
  const [data, setData] = useState<{ key: string; span: Span; value: Snapshot }>()
  const [problem, setProblem] = useState('')
  const [connected, setConnected] = useState(false)
  useEffect(() => {
    setProblem('')
    setConnected(false)
    if (!key) {
      setData(undefined)
      return
    }
    const controller = new AbortController()
    const { signal } = controller
    let pending = false,
      fetching = false
    let timer: ReturnType<typeof setTimeout> | undefined
    function schedule() {
      pending = true
      if (!fetching && !timer && !signal.aborted) timer = setTimeout(refresh, 180)
    }
    async function refresh() {
      timer = undefined
      fetching = true
      pending = false
      try {
        const value = await snapshot(key, span, signal)
        if (!signal.aborted) {
          setData({ key, span, value })
          setProblem('')
        }
      } catch (e) {
        if (!signal.aborted) setProblem((e as Error).message)
      } finally {
        fetching = false
        if (pending) schedule()
      }
    }
    let retry: ReturnType<typeof setTimeout>
    async function stream() {
      try {
        const res = await fetch('/api/events', { headers: { 'X-API-Key': key }, signal })
        if (!res.ok || !res.body || !res.headers.get('content-type')?.includes('text/event-stream'))
          throw new Error('Event stream disconnected.')
        if (signal.aborted) return
        setConnected(true)
        const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
        let buffer = ''
        while (!signal.aborted) {
          const { done, value } = await reader.read()
          if (done) break
          buffer += value
          let i: number
          while ((i = buffer.indexOf('\n\n')) >= 0) {
            if (buffer.slice(0, i).startsWith('event:')) schedule()
            buffer = buffer.slice(i + 2)
          }
        }
      } catch {
        /* Reconnect after transient network failures. */
      }
      if (!signal.aborted) {
        setConnected(false)
        retry = setTimeout(stream, 2500)
      }
    }
    void refresh()
    void stream()
    // Also expires blocks and slides the reporting window when no requests arrive.
    const poll = setInterval(schedule, 15000)
    return () => {
      controller.abort()
      clearTimeout(timer)
      clearTimeout(retry)
      clearInterval(poll)
    }
  }, [key, span])
  return { value: data?.key === key && data?.span === span ? data.value : undefined, problem, connected }
}
