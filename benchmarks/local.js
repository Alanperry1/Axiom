import http from 'k6/http'
import { check, fail, sleep } from 'k6'
import { Trend } from 'k6/metrics'

const direct = new Trend('upstream_ms', true)
const proxied = new Trend('gateway_ms', true)
export const options = {
  scenarios: { baseline: { executor: 'shared-iterations', vus: 1, iterations: 60, maxDuration: '45s' } },
  thresholds: { checks: ['rate==1'], upstream_ms: ['p(95)<1000'], gateway_ms: ['p(95)<1000'] },
  summaryTrendStats: ['avg', 'med', 'p(95)', 'max'],
}

export function setup() {
  for (const port of [8081, 8080]) {
    const response = http.get('http://127.0.0.1:' + port + '/health', { redirects: 0 })
    if (response.status !== 200 || response.headers['X-Axiom-Demo'] !== 'v1') {
      fail('Start the demo and gateway, point the upstream at the demo, and unblock the loopback IP before benchmarking.')
    }
  }
}

export default function () {
  const upstream = http.get('http://127.0.0.1:8081/v1/status', { redirects: 0 })
  direct.add(upstream.timings.duration)
  check(upstream, { 'demo returned 200': r => r.status === 200 })
  const gateway = http.get('http://127.0.0.1:8080/v1/status', { redirects: 0 })
  proxied.add(gateway.timings.duration)
  check(gateway, { 'gateway returned 200': r => r.status === 200 })
  sleep(0.15)
}
