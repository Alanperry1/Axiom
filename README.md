# Axiom

Axiom is a single-machine API security gateway written in Go. It reverse-proxies HTTP requests, checks them against configurable detection rules, rate-limits each source IP, and records the result in SQLite. The React console shows incoming traffic and lets an operator investigate incidents or change the firewall while the gateway is running.

![Axiom dashboard showing sample traffic, threat distribution, and recent incidents](docs/dashboard.webp)

## Run locally

You need Go 1.24 or later, a C compiler for the SQLite driver, and Node.js 22.12+ with npm for the dashboard. Python 3 runs the command-line simulator. k6 runs the optional benchmark.

From the repository root, start these commands in separate terminals.

| Terminal | Command | Service |
| --- | --- | --- |
| 1 | `make demo` | Demo upstream at `127.0.0.1:8081` |
| 2 | `make run` | Proxy at `127.0.0.1:8080` and management API at `127.0.0.1:9090` |
| 3 | `make dashboard` | Vite dashboard at `http://127.0.0.1:5173` |

Open the dashboard and choose **Connect gateway**. The gateway prints its management key file location at startup. On Linux the default is `~/.config/axiom/api.key`. You can also set `AXIOM_API_KEY` before starting the gateway. The dashboard keeps the supplied key in the current browser tab's session storage.

**Sample data** opens an interactive preview with synthetic traffic. **Live gateway** shows records from the running instance. A fresh live database starts with zero requests.

For a built dashboard, run `make build` and then `make run`. Open `http://127.0.0.1:9090`. The Go process serves `dashboard/dist` and the management API from the same origin. `make build` also produces `bin/sentinel`. Run the binary from the repository root so it can find the configuration and dashboard.

The equivalent development commands are `go run ./demo`, `go run ./cmd/sentinel`, and `cd dashboard && npm install && npm run dev`. The command directory follows the original `sentinel` entry point.

## Try a request and a block

Send a normal request through Axiom, then run the fixed local simulation.

```sh
curl http://127.0.0.1:8080/v1/catalog
make simulate
```

With the default rules, a fresh or unblocked loopback source, and a full rate-limit bucket, the simulator sends **seven requests**. Three reach the demo API. The next three contain inert fixture markers for SQL injection, cross-site scripting, and path traversal. Each produces a 403 and an incident. The third strike activates an IP block, so the seventh request receives a 403 before rule inspection.

Open **Incidents** to inspect a match. In **Firewall**, unblock `127.0.0.1` to resume ordinary traffic immediately, or wait five minutes for automatic expiry. The management connection remains available during a data-plane block. The dashboard's **Run simulation** control and the Python CLI invoke the same authenticated runner. It uses a fixed request sequence, a loopback proxy, and the local demo upstream.

## Request flow

```mermaid
flowchart LR
    Client --> Proxy["Go proxy · 8080"]
    Proxy --> IP["IP block check"]
    IP --> Rate["Token bucket per IP"]
    Rate --> Rules["Compiled detection rules"]
    Rules --> Upstream["Upstream API · 8081"]
    IP -->|blocked| Log
    Rate -->|limited| Log
    Rules -->|matched| Log
    Upstream -->|response| Log["SQLite request log"]
    Log -->|commit| Events["SSE notification"]
    Events --> UI["React dashboard"]
    UI -->|API key| Admin["Management API · 9090"]
    Admin -->|rules, thresholds, blocks| Proxy
```

- The proxy determines the source from the transport peer. It rebuilds forwarding headers for the upstream. A client-supplied forwarding header cannot choose the firewall identity.
- Each source has its own token bucket. A mutex protects bucket creation, reconfiguration, and idle-bucket cleanup. A burst can consume available tokens immediately, then the bucket refills at the configured rate.
- Go regular expressions compile when rules change. A request uses a snapshot of the rule set and upstream. The first enabled match in rule-ID order determines the incident. Inspection covers the decoded URL path, parsed query fields, headers, and bounded request body.
- A transaction records the request, updates the strike window, and applies any resulting automatic block. Both a rule match and a rate-limit denial count as a strike. Manual unblocking clears the source's accumulated strikes.
- An authenticated SSE connection publishes committed request metadata and management changes. Subscribers have bounded queues. The dashboard batches refreshes, reconnects automatically, and reads SQLite-backed snapshots to catch up.

## Dashboard

| View | Operator actions |
| --- | --- |
| Overview | Inspect requests, blocked traffic, rule matches, average latency, and threat distribution over 1, 6, or 24 hours |
| Live traffic | Search the latest 200 requests, filter by action, and open response details |
| Incidents | Filter by severity and inspect the source IP, endpoint, and mitigation |
| Firewall | Add timed or indefinite blocks and unblock a source |
| Security rules | Create, edit, enable, disable, and delete Go regex rules |
| Settings | Change the upstream URL, token rate, burst, strike threshold, strike window, and block duration |

## Configuration and storage

`config.yaml` defines the listeners and database path. On first start, its settings and rules seed `data/axiom.db`. After initialization, the dashboard and REST API persist changes in SQLite and apply them immediately. Restarting preserves edited rules, settings, request history, and active blocks. Use `go run ./cmd/sentinel -config path/to/config.yaml` for a different configuration.

| Default setting | Value |
| --- | --- |
| Upstream | `http://127.0.0.1:8081` |
| Rate / burst | 25 requests per second / 50 tokens per IP |
| Automatic block | 3 strikes within 60 seconds |
| Automatic block duration | 300 seconds |
| Request body limit | 1 MiB |

The log stores the timestamp, source IP, method, escaped path, response status, latency, action, and matched rule name and severity. Query strings, bodies, and header values are excluded. Timestamps use Unix milliseconds. Recorded latency covers gateway processing and upstream response handling through the start of audit logging.

## Management API

All `/api/*` routes require the `X-API-Key` header. The management listener binds to a loopback IP. `GET /health` on that listener is public. The proxy listener forwards the upstream's routes independently, including any upstream `/api/*` paths.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/stats?range=24h` | Totals, 48 time buckets, and counts by rule |
| GET | `/api/requests`, `/api/incidents` | Newest records first. Use `limit` (1–500) and `before` (exclusive ID) for pagination |
| GET, POST | `/api/blocked-ips` | List active blocks or upsert a block using `ip`, `reason`, and `duration_seconds`. Zero means indefinite |
| DELETE | `/api/blocked-ips/{ip}` | Unblock a source |
| GET, POST | `/api/rules` | List or create detection rules |
| PUT, DELETE | `/api/rules/{id}` | Replace or delete a rule |
| GET, PUT | `/api/settings` | Read or replace runtime settings |
| GET | `/api/events` | SSE stream with `request` frames for committed requests and `update` frames for snapshots |
| POST | `/api/simulate` | Run the local fixture sequence and return sent and blocked counts |
| GET | `/health` | Process health |

A custom rule accepts a name, severity (`low`, `medium`, `high`, or `critical`), Go regular expression, and enabled flag. For example, this rule is suitable for a project-specific test marker.

```json
{"name":"Integration fixture","severity":"low","pattern":"MY_TEST_MARKER","enabled":true}
```

## Tests and benchmark

```sh
make test
go vet ./...
go test ./internal/detection -run '^$' -bench BenchmarkInspect -benchmem
make bench
```

The Go suite covers rule matching, concurrent bucket use, refill timing, forwarding, credential checks, automatic blocking, persistence across restarts, rule edits during traffic, request pagination, body limits, upstream failure, and SSE delivery. `make test` enables Go's race detector.

The k6 baseline sends a benign request directly to the demo API and through the gateway in each of 60 iterations, with one virtual user and a 150 ms pause between iterations. Start both services and clear any active loopback block first.

| Local baseline | Median | p95 |
| --- | ---: | ---: |
| Direct demo API | 0.56 ms | 0.99 ms |
| Through Axiom | 2.81 ms | 3.83 ms |

Measured on Linux/amd64 with an Intel Core i5-1035G1, SQLite WAL, and the default rules. All 120 response checks passed. These measurements describe a low-concurrency loopback workload.

## Scope and license

Axiom demonstrates a single-process, rule-based HTTP gateway. Regex signatures can miss threats or flag legitimate input. The gateway accepts uncompressed HTTP request bodies and rejects tunnels and protocol upgrades. Audit history grows with traffic. The single SQLite connection serializes writes, which also limits throughput under contention.

Axiom is distributed under the [MIT License](LICENSE). Font and component notices ship with the [dashboard](dashboard/public/third-party.txt).
