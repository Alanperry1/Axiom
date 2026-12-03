package detection

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"axiom/internal/config"
)

type compiled struct {
	rule    config.Rule
	pattern *regexp.Regexp
}

type Engine struct{ active []compiled }

func Compile(rules []config.Rule) (*Engine, error) {
	e := &Engine{}
	for _, r := range rules {
		if strings.TrimSpace(r.Name) == "" || len(r.Name) > 80 {
			return nil, errors.New("rule name must contain 1–80 bytes")
		}
		if r.Severity != "low" && r.Severity != "medium" && r.Severity != "high" && r.Severity != "critical" {
			return nil, errors.New("unknown severity")
		}
		if r.Pattern == "" || len(r.Pattern) > 2048 {
			return nil, errors.New("pattern must contain 1–2048 bytes")
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return nil, err
		}
		if r.Enabled {
			e.active = append(e.active, compiled{r, re})
		}
	}
	return e, nil
}

// Inspect the decoded URL, individual headers and body without retaining their contents.
func (e *Engine) Match(r *http.Request, body []byte) *config.Rule {
	fields := []string{r.URL.Path, r.Host}
	for k, values := range r.URL.Query() {
		fields = append(fields, k)
		fields = append(fields, values...)
	}
	for key, values := range r.Header {
		fields = append(fields, key)
		fields = append(fields, values...)
	}
	if len(body) > 0 {
		raw := string(body)
		fields = append(fields, raw)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			if decoded, err := url.QueryUnescape(raw); err == nil && decoded != raw {
				fields = append(fields, decoded)
			}
		}
	}
	for i := range e.active {
		for _, field := range fields {
			if e.active[i].pattern.MatchString(field) {
				return &e.active[i].rule
			}
		}
	}
	return nil
}
