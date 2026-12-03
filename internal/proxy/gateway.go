package proxy

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"axiom/internal/config"
	"axiom/internal/detection"
	"axiom/internal/firewall"
	"axiom/internal/ratelimit"
	"axiom/internal/storage"
)

const MaxBody = 1 << 20

var ErrInvalid = errors.New("invalid configuration")

type Gateway struct {
	mu        sync.RWMutex
	settings  config.Settings
	rules     []config.Rule
	engine    *detection.Engine
	upstream  *httputil.ReverseProxy
	limit     *ratelimit.Limiter
	db        *storage.Store
	listeners []string
	publish   func(*storage.Event)
}

func New(db *storage.Store, publish func(*storage.Event), listeners ...string) (*Gateway, error) {
	c, err := db.Settings()
	if err != nil {
		return nil, err
	}
	if err = c.Validate(listeners...); err != nil {
		return nil, err
	}
	rules, err := db.Rules()
	if err != nil {
		return nil, err
	}
	engine, err := detection.Compile(rules)
	if err != nil {
		return nil, err
	}
	return &Gateway{
		settings: c, rules: rules, engine: engine,
		upstream: reverseProxy(c.Upstream), limit: ratelimit.New(c.Rate, c.Burst),
		db: db, publish: publish, listeners: listeners,
	}, nil
}

var transport = &http.Transport{
	Proxy: nil, DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	MaxIdleConns: 100, MaxIdleConnsPerHost: 32, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 5 * time.Second,
	ResponseHeaderTimeout: 15 * time.Second, ExpectContinueTimeout: time.Second,
}

func reverseProxy(raw string) *httputil.ReverseProxy {
	u, _ := url.Parse(raw)
	return &httputil.ReverseProxy{Transport: transport, Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(u)
		r.SetXForwarded()
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) { reject(w, 502, "upstream unavailable") }}
}

func (g *Gateway) Settings() config.Settings {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.settings
}

func (g *Gateway) Rules() []config.Rule {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return append([]config.Rule{}, g.rules...)
}

func (g *Gateway) UpdateSettings(c config.Settings) error {
	if err := c.Validate(g.listeners...); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.db.SaveSettings(c); err != nil {
		return err
	}
	g.settings = c
	g.upstream = reverseProxy(c.Upstream)
	g.limit.Configure(c.Rate, c.Burst)
	g.publish(nil)
	return nil
}

func (g *Gateway) ChangeRule(rule config.Rule, remove bool) (config.Rule, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	rules := slices.Clone(g.rules)
	if rule.ID == 0 {
		rules = append(rules, rule)
	} else {
		i := slices.IndexFunc(rules, func(r config.Rule) bool { return r.ID == rule.ID })
		if i < 0 {
			return rule, sql.ErrNoRows
		}
		if remove {
			rules = slices.Delete(rules, i, i+1)
		} else {
			rules[i] = rule
		}
	}
	engine, err := detection.Compile(rules)
	if err != nil {
		return rule, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if remove {
		err = g.db.DeleteRule(rule.ID)
	} else {
		created := rule.ID == 0
		rule.ID, err = g.db.SaveRule(rule)
		if created {
			rules[len(rules)-1] = rule
		}
	}
	if err != nil {
		return rule, err
	}
	g.rules = rules
	g.engine = engine
	g.publish(nil)
	return rule, nil
}

type capture struct {
	http.ResponseWriter
	status int
}

func (w *capture) WriteHeader(status int) {
	if status >= 200 && w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *capture) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}

func (w *capture) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func reject(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	g.mu.RLock()
	c, engine, upstream := g.settings, g.engine, g.upstream
	g.mu.RUnlock()
	ip := firewall.Peer(r.RemoteAddr)
	ev := storage.Event{IP: ip, Method: r.Method, Path: r.URL.EscapedPath(), Action: "allowed"}
	if ev.Path == "" {
		ev.Path = "/"
	}
	if len(ev.Path) > 1024 {
		ev.Path = ev.Path[:1024]
	}
	writer := &capture{ResponseWriter: w}
	defer func() {
		ev.Latency = float64(time.Since(start).Microseconds()) / 1000
		ev.Time = time.Now().UnixMilli()
		ev.Status = writer.status
		if ev.Status == 0 {
			ev.Status = 200
		}
		if ev.Action == "allowed" && ev.Status == 502 {
			ev.Action = "upstream_error"
		}
		if err := g.db.Record(&ev, c); err != nil {
			log.Printf("record request: %v", err)
			return
		}
		g.publish(&ev)
	}()
	blocked, err := g.db.IsBlocked(ip, start.UnixMilli())
	if err != nil {
		ev.Action = "rejected"
		reject(writer, 503, "firewall unavailable")
		return
	}
	if blocked {
		ev.Action = "blocked"
		reject(writer, 403, "source IP blocked")
		return
	}
	if !g.limit.Allow(ip, start) {
		ev.Action = "rate_limited"
		reject(writer, 429, "rate limit exceeded")
		return
	}
	if r.Method == http.MethodConnect || r.Header.Get("Upgrade") != "" {
		ev.Action = "rejected"
		reject(writer, 400, "HTTP tunneling and upgrades are unsupported")
		return
	}
	if enc := r.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		ev.Action = "rejected"
		reject(writer, 415, "send an uncompressed request body")
		return
	}
	var body []byte
	if r.Body != nil && r.Body != http.NoBody {
		limited := http.MaxBytesReader(writer, r.Body, MaxBody)
		body, err = io.ReadAll(limited)
		limited.Close()
		if err != nil {
			ev.Action = "rejected"
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				reject(writer, 413, "request body exceeds 1 MiB")
			} else {
				reject(writer, 400, "invalid request body")
			}
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	if hit := engine.Match(r, body); hit != nil {
		ev.Action = "blocked"
		ev.Threat = hit.Name
		ev.Severity = hit.Severity
		reject(writer, 403, "request matched a security rule")
		return
	}
	upstream.ServeHTTP(writer, r)
}
