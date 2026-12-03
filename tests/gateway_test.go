package tests

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"axiom/internal/api"
	"axiom/internal/config"
	"axiom/internal/proxy"
	"axiom/internal/storage"
)

type system struct {
	t        *testing.T
	store    *storage.Store
	gw       *proxy.Gateway
	admin    *httptest.Server
	hub      *api.Hub
	path     string
	defaults config.Config
	hits     atomic.Int32
}

const testKey = "unit-test-management-key"

func newSystem(t *testing.T) *system {
	t.Helper()
	c, err := config.Load("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := &system{t: t, path: filepath.Join(t.TempDir(), "test.db"), defaults: c}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		w.Header().Set("X-Route", r.URL.RequestURI())
		w.Header().Set("X-Seen-Peer", r.Header.Get("X-Forwarded-For"))
		io.Copy(w, r.Body)
	}))
	t.Cleanup(up.Close)
	s.defaults.Settings.Upstream = up.URL
	s.start()
	t.Cleanup(func() { s.stop() })
	return s
}

func (s *system) start() {
	var err error
	s.store, err = storage.Open(s.path, s.defaults.Settings, s.defaults.Rules)
	if err != nil {
		s.t.Fatal(err)
	}
	s.hub = api.NewHub()
	s.gw, err = proxy.New(s.store, s.hub.Publish, s.defaults.ProxyListen, s.defaults.ManagementListen)
	if err != nil {
		s.t.Fatal(err)
	}
	s.admin = httptest.NewServer((&api.Server{DB: s.store, Gateway: s.gw, Hub: s.hub, Key: testKey, Dashboard: s.t.TempDir()}).Handler())
}

func (s *system) stop() {
	s.hub.Close()
	s.admin.Close()
	if err := s.store.Close(); err != nil {
		s.t.Fatal(err)
	}
}

func (s *system) management(method, path, key string, body any, want int) []byte {
	s.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	r, err := http.NewRequest(method, s.admin.URL+path, reader)
	if err != nil {
		s.t.Fatal(err)
	}
	r.Header.Set("X-API-Key", key)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	if res.StatusCode != want {
		s.t.Fatalf("%s %s: %d, want %d: %s", method, path, res.StatusCode, want, data)
	}
	return data
}

func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (s *system) request(path, body, marker string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.RemoteAddr = "192.0.2.50:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.5")
	if marker != "" {
		r.Header.Set("X-Axiom-Fixture", marker)
	}
	w := httptest.NewRecorder()
	s.gw.ServeHTTP(w, r)
	return w
}

func TestProxyAndPersistentMitigation(t *testing.T) {
	s := newSystem(t)
	s.management("GET", "/health", "", nil, 200)
	for _, p := range []string{"stats", "requests", "incidents", "blocked-ips", "rules", "settings", "events"} {
		s.management("GET", "/api/"+p, "", nil, 401)
	}
	s.management("POST", "/api/blocked-ips", "incorrect", map[string]string{"ip": "192.0.2.3"}, 401)
	w := s.request("/catalog?token=omit-this", "body intact", "")
	if w.Code != 200 || w.Body.String() != "body intact" || w.Header().Get("X-Route") != "/catalog?token=omit-this" || w.Header().Get("X-Seen-Peer") != "192.0.2.50" {
		t.Fatalf("forward: %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	for _, m := range []string{"AXIOM_FIXTURE_SQLI", "AXIOM_FIXTURE_XSS", "AXIOM_FIXTURE_PATH"} {
		if got := s.request("/catalog", "", m).Code; got != 403 {
			t.Fatal(got)
		}
	}
	if got := s.request("/catalog", "", "").Code; got != 403 {
		t.Fatal("automatic block missing", got)
	}
	if s.hits.Load() != 1 {
		t.Fatal("blocked traffic reached upstream")
	}
	stats := decode[storage.Stats](t, s.management("GET", "/api/stats?range=1h", testKey, nil, 200))
	if stats.Total != 5 || stats.Blocked != 4 || stats.Threats != 3 || len(stats.Series) != 48 || len(stats.Breakdown) != 3 {
		t.Fatalf("stats: %+v", stats)
	}
	rows := decode[[]storage.Event](t, s.management("GET", "/api/requests?limit=2", testKey, nil, 200))
	next := decode[[]storage.Event](t, s.management("GET", fmt.Sprintf("/api/requests?before=%d", rows[1].ID), testKey, nil, 200))
	if len(next) != 3 || next[2].Path != "/catalog" || next[2].IP != "192.0.2.50" {
		t.Fatalf("cursor or logged metadata: %+v", next)
	}
	s.stop()
	s.start()
	incidents := decode[[]storage.Event](t, s.management("GET", "/api/incidents", testKey, nil, 200))
	if len(incidents) != 3 {
		t.Fatal("incidents lost")
	}
	if s.request("/catalog", "", "").Code != 403 {
		t.Fatal("block lost after restart")
	}
	s.management("DELETE", "/api/blocked-ips/192.0.2.50", testKey, nil, 204)
	if s.request("/catalog", "", "").Code != 200 {
		t.Fatal("unblock failed")
	}
	s.management("POST", "/api/blocked-ips", testKey, map[string]string{"ip": "192.0.2.50"}, 201)
	if s.request("/catalog", "", "").Code != 403 {
		t.Fatal("manual block failed")
	}
}

func TestSettingsRuleLifecycleAndLimits(t *testing.T) {
	s := newSystem(t)
	rule := config.Rule{Name: "Demo marker", Severity: "low", Pattern: "INERT_CHECK", Enabled: true}
	created := decode[config.Rule](t, s.management("POST", "/api/rules", testKey, rule, 201))
	path := fmt.Sprintf("/api/rules/%d", created.ID)
	if s.request("/v1/search", "INERT_CHECK", "").Code != 403 {
		t.Fatal("custom rule missed")
	}
	rule.Pattern = "["
	s.management("PUT", path, testKey, rule, 400)
	if s.request("/v1/search", "INERT_CHECK", "").Code != 403 {
		t.Fatal("bad patch changed active rule")
	}
	rule.Pattern = "INERT_CHECK"
	rule.Enabled = false
	s.management("PUT", path, testKey, rule, 200)
	if s.request("/v1/search", "INERT_CHECK", "").Code != 200 {
		t.Fatal("disabled rule still active")
	}
	s.management("DELETE", path, testKey, nil, 204)
	s.management("DELETE", path, testKey, nil, 404)
	cfg := s.gw.Settings()
	cfg.Burst = 1
	cfg.Rate = 0.01
	cfg.Threshold = 2
	s.management("PUT", "/api/settings", testKey, cfg, 200)
	s.stop()
	s.start()
	if s.gw.Settings() != cfg || len(s.gw.Rules()) != 3 {
		t.Fatal("configuration was not persisted")
	}
	if s.request("/", "", "").Code != 200 || s.request("/", "", "").Code != 429 || s.request("/", "", "").Code != 403 {
		t.Fatal("rate limiter and persisted strike threshold failed")
	}
	cfg.Upstream = "http://localhost:8080"
	s.management("PUT", "/api/settings", testKey, cfg, 400)
	cfg.Upstream = "file:///tmp"
	s.management("PUT", "/api/settings", testKey, cfg, 400)
	s.management("GET", "/api/stats?range=bogus", testKey, nil, 400)
	s.management("POST", "/api/blocked-ips", testKey, map[string]string{"ip": "bad address"}, 400)
}

func TestBlockExpiryBodyLimitAndUpstreamFailure(t *testing.T) {
	s := newSystem(t)
	now := time.Now().UnixMilli()
	if err := s.store.Block(storage.Block{IP: "192.0.2.50", Created: now - 2000, Expires: now - 1, Reason: "expired"}); err != nil {
		t.Fatal(err)
	}
	if s.request("/", "", "").Code != 200 {
		t.Fatal("expired block enforced")
	}
	if got := s.request("/", strings.Repeat("a", proxy.MaxBody+1), "").Code; got != 413 {
		t.Fatal(got)
	}
	if s.hits.Load() != 1 {
		t.Fatal("oversized request forwarded")
	}
	c := s.gw.Settings()
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	c.Upstream = dead.URL
	s.management("PUT", "/api/settings", testKey, c, 200)
	if s.request("/", "", "").Code != 502 {
		t.Fatal("upstream error not surfaced")
	}
}

func TestAuthenticatedEventStream(t *testing.T) {
	s := newSystem(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", s.admin.URL+"/api/events", nil)
	req.Header.Set("X-API-Key", testKey)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal(res.Status)
	}
	reader := bufio.NewReader(res.Body)
	readLine := func() string {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(line, "\n")
	}
	if readLine() != "event: update" || readLine() != "data: {}" || readLine() != "" {
		t.Fatal("missing initial update")
	}
	s.request("/?private=omitted", "", "AXIOM_FIXTURE_XSS")
	if readLine() != "event: request" {
		t.Fatal("missing request frame")
	}
	event := decode[storage.Event](t, []byte(strings.TrimPrefix(readLine(), "data: ")))
	if event.ID == 0 || event.Threat != "Cross-site scripting" || event.Path != "/" || event.Action != "blocked" || readLine() != "" {
		t.Fatalf("unexpected SSE event: %+v", event)
	}
}

func TestConcurrentInspectionAndRuleEdits(t *testing.T) {
	s := newSystem(t)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.request("/catalog", "ok", "") }()
	}
	for i := 0; i < 5; i++ {
		r := s.gw.Rules()[0]
		r.Enabled = !r.Enabled
		if _, err := s.gw.ChangeRule(r, false); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	events, err := s.store.Events(false, 20, 0)
	if err != nil || len(events) != 10 {
		t.Fatalf("audit records: %d, %v", len(events), err)
	}
}
