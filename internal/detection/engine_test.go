package detection_test

import (
	"net/http/httptest"
	"net/url"
	"testing"

	"axiom/internal/config"
	"axiom/internal/detection"
)

func TestConfiguredRules(t *testing.T) {
	cfg, err := config.Load("../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	engine, err := detection.Compile(cfg.Rules)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, path, header, body, want string }{
		{"ordinary", "/v1/catalog?q=blue+notebook", "", "", ""},
		{"query field", "/v1/search?q=" + url.QueryEscape("AXIOM_FIXTURE_SQLI"), "", "", "SQL injection"},
		{"header field", "/v1/comments", "AXIOM_FIXTURE_XSS", "", "Cross-site scripting"},
		{"body field", "/v1/files", "", "AXIOM_FIXTURE_PATH", "Path traversal"},
		{"SQL keywords", "/v1/search", "", "union  select", "SQL injection"},
		{"markup token", "/v1/comments", "", "<script", "Cross-site scripting"},
		{"relative path component", "/one/../two", "", "", "Path traversal"},
		{"form decoding", "/v1/search", "", "q=AXIOM%5fFIXTURE%5fSQLI", "SQL injection"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", tc.path, nil)
			r.Header.Set("X-Test", tc.header)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			hit := engine.Match(r, []byte(tc.body))
			got := ""
			if hit != nil {
				got = hit.Name
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	cfg.Rules[0].Enabled = false
	engine, err = detection.Compile(cfg.Rules)
	if err != nil {
		t.Fatal(err)
	}
	if engine.Match(httptest.NewRequest("GET", "/AXIOM_FIXTURE_SQLI", nil), nil) != nil {
		t.Fatal("disabled rule matched")
	}
	cfg.Rules[0].Pattern = "["
	if _, err = detection.Compile(cfg.Rules); err == nil {
		t.Fatal("invalid disabled expression accepted")
	}
}

func BenchmarkInspect(b *testing.B) {
	cfg, err := config.Load("../../config.yaml")
	if err != nil {
		b.Fatal(err)
	}
	engine, err := detection.Compile(cfg.Rules)
	if err != nil {
		b.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/v1/catalog?sort=name", nil)
	r.Header.Set("Content-Type", "application/json")
	body := []byte(`{"name":"blue notebook"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		engine.Match(r, body)
	}
}
