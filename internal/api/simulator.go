package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"axiom/internal/config"
)

const DemoURL = "http://127.0.0.1:8081"

type Simulator struct {
	target string
	mu     sync.Mutex
	client *http.Client
}

func LocalSimulator(listen string) *Simulator {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return nil
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if host == "::" {
		host = "::1"
	}
	if !net.ParseIP(host).IsLoopback() {
		return nil
	}
	return &Simulator{target: "http://" + net.JoinHostPort(host, port), client: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{Proxy: nil}}}
}

func (s *Simulator) send(ctx context.Context, url, marker string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, "", err
	}
	if marker != "" {
		req.Header.Set("X-Axiom-Fixture", marker)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	return res.StatusCode, res.Header.Get("X-Axiom-Demo"), err
}

func (s *Simulator) Run(w http.ResponseWriter, r *http.Request, c config.Settings) {
	if c.Upstream != DemoURL {
		problem(w, 409, "simulation requires the local demo upstream at "+DemoURL)
		return
	}
	if !s.mu.TryLock() {
		problem(w, 409, "a simulation is already running")
		return
	}
	defer s.mu.Unlock()
	status, tag, err := s.send(r.Context(), DemoURL+"/health", "")
	if err != nil || status != 200 || tag != "v1" {
		problem(w, 409, "start the local demo API with make demo")
		return
	}
	fixtures := []struct{ path, marker string }{
		{"/v1/catalog", ""}, {"/v1/orders", ""}, {"/v1/status", ""},
		{"/v1/search", "AXIOM_FIXTURE_SQLI"}, {"/v1/comments", "AXIOM_FIXTURE_XSS"}, {"/v1/files", "AXIOM_FIXTURE_PATH"}, {"/v1/catalog", ""},
	}
	blocked := 0
	for i, f := range fixtures {
		if i > 0 {
			select {
			case <-time.After(100 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		code, _, err := s.send(r.Context(), s.target+f.path, f.marker)
		if err != nil {
			problem(w, 502, "could not reach local proxy")
			return
		}
		if code == 403 || code == 429 {
			blocked++
		}
	}
	respond(w, 200, map[string]int{"sent": len(fixtures), "blocked": blocked})
}
