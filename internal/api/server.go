package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"axiom/internal/config"
	"axiom/internal/firewall"
	"axiom/internal/proxy"
	"axiom/internal/storage"
)

type Server struct {
	DB        *storage.Store
	Gateway   *proxy.Gateway
	Hub       *Hub
	Key       string
	Simulator *Simulator
	Dashboard string
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func result(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err == nil:
		respond(w, status, v)
	case errors.Is(err, sql.ErrNoRows):
		problem(w, 404, "record not found")
	case errors.Is(err, proxy.ErrInvalid):
		problem(w, 400, err.Error())
	default:
		log.Printf("management API: %v", err)
		problem(w, 500, "database request failed")
	}
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		problem(w, 400, "invalid JSON object: "+err.Error())
		return false
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		problem(w, 400, "send exactly one JSON object")
		return false
	}
	return true
}

func ruleID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, 400, "invalid rule ID")
		return 0, false
	}
	return id, true
}

func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		spans := map[string]time.Duration{"": 24 * time.Hour, "1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour}
		span, ok := spans[r.URL.Query().Get("range")]
		if !ok {
			problem(w, 400, "range must be 1h, 6h or 24h")
			return
		}
		stats, err := s.DB.Stats(time.Now(), span)
		result(w, 200, stats, err)
	})
	list := func(w http.ResponseWriter, r *http.Request) {
		limit := 100
		q := r.URL.Query()
		if raw := q.Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 500 {
				problem(w, 400, "limit must be 1–500")
				return
			}
			limit = n
		}
		var before int64
		if raw := q.Get("before"); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 1 {
				problem(w, 400, "before must be a positive request ID")
				return
			}
			before = n
		}
		rows, err := s.DB.Events(r.URL.Path == "/api/incidents", limit, before)
		result(w, 200, rows, err)
	}
	m.HandleFunc("GET /api/requests", list)
	m.HandleFunc("GET /api/incidents", list)
	m.HandleFunc("GET /api/blocked-ips", func(w http.ResponseWriter, r *http.Request) {
		ips, err := s.DB.Blocks(time.Now().UnixMilli())
		result(w, 200, ips, err)
	})
	m.HandleFunc("POST /api/blocked-ips", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IP       string `json:"ip"`
			Reason   string `json:"reason"`
			Duration int    `json:"duration_seconds"`
		}
		if !read(w, r, &in) {
			return
		}
		ip, err := firewall.Canonical(strings.TrimSpace(in.IP))
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		if in.Duration < 0 || in.Duration > 604800 || len(in.Reason) > 160 {
			problem(w, 400, "duration must be 0–604800 seconds and reason at most 160 bytes")
			return
		}
		b := storage.Block{IP: ip, Reason: strings.TrimSpace(in.Reason), Created: time.Now().UnixMilli()}
		if b.Reason == "" {
			b.Reason = "Manual block"
		}
		if in.Duration > 0 {
			b.Expires = b.Created + int64(in.Duration)*1000
		}
		err = s.DB.Block(b)
		if err == nil {
			s.Hub.Publish(nil)
		}
		result(w, 201, b, err)
	})
	m.HandleFunc("DELETE /api/blocked-ips/{ip}", func(w http.ResponseWriter, r *http.Request) {
		ip, err := firewall.Canonical(r.PathValue("ip"))
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		if err = s.DB.Unblock(ip); err != nil {
			result(w, 200, nil, err)
			return
		}
		s.Hub.Publish(nil)
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /api/rules", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, s.Gateway.Rules()) })
	save := func(w http.ResponseWriter, r *http.Request) {
		var rule config.Rule
		if !read(w, r, &rule) {
			return
		}
		status := http.StatusCreated
		rule.ID = 0
		if r.Method == "PUT" {
			id, ok := ruleID(w, r)
			if !ok {
				return
			}
			rule.ID = id
			status = 200
		}
		rule, err := s.Gateway.ChangeRule(rule, false)
		result(w, status, rule, err)
	}
	m.HandleFunc("POST /api/rules", save)
	m.HandleFunc("PUT /api/rules/{id}", save)
	m.HandleFunc("DELETE /api/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := ruleID(w, r)
		if !ok {
			return
		}
		_, err := s.Gateway.ChangeRule(config.Rule{ID: id}, true)
		if err != nil {
			result(w, 200, nil, err)
			return
		}
		w.WriteHeader(204)
	})
	m.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, s.Gateway.Settings()) })
	m.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var c config.Settings
		if !read(w, r, &c) {
			return
		}
		err := s.Gateway.UpdateSettings(c)
		result(w, 200, c, err)
	})
	m.Handle("GET /api/events", s.Hub)
	m.HandleFunc("POST /api/simulate", func(w http.ResponseWriter, r *http.Request) {
		if s.Simulator == nil {
			problem(w, 409, "local simulator unavailable")
			return
		}
		s.Simulator.Run(w, r, s.Gateway.Settings())
	})
	root := http.NewServeMux()
	root.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	expected := sha256.Sum256([]byte(s.Key))
	root.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		provided := sha256.Sum256([]byte(r.Header.Get("X-API-Key")))
		if s.Key == "" || subtle.ConstantTimeCompare(expected[:], provided[:]) != 1 {
			problem(w, 401, "valid X-API-Key required")
			return
		}
		m.ServeHTTP(w, r)
	}))
	if s.Dashboard != "" {
		static := http.NewServeMux()
		static.Handle("GET /", http.FileServer(http.Dir(s.Dashboard)))
		root.Handle("/", static)
	}
	return root
}
