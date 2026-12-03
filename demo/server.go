package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Axiom-Demo", "v1"); w.WriteHeader(200) })
	for _, path := range []string{"/v1/catalog", "/v1/orders", "/v1/status", "/v1/search", "/v1/comments", "/v1/files"} {
		m.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"service": "axiom-demo", "path": r.URL.Path, "status": "ok"})
		})
	}
	s := &http.Server{Addr: "127.0.0.1:8081", Handler: m, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("demo API http://%s", s.Addr)
	log.Fatal(s.ListenAndServe())
}
