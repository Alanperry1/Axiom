package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"axiom/internal/api"
	"axiom/internal/config"
	"axiom/internal/proxy"
	"axiom/internal/storage"
)

func apiKey() (string, error) {
	if key := strings.TrimSpace(os.Getenv("AXIOM_API_KEY")); key != "" {
		return key, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "axiom")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "api.key")
	key, err := storedKey(path)
	if err == nil {
		log.Printf("management API key file: %s", path)
	}
	return key, err
}

func storedKey(path string) (string, error) {
	read := func() (string, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(string(data))
		if key == "" {
			return "", fmt.Errorf("empty key file %s", path)
		}
		return key, nil
	}
	if key, err := read(); !errors.Is(err, os.ErrNotExist) {
		return key, err
	}

	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw[:])
	f, err := os.CreateTemp(filepath.Dir(path), ".api-key-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := fmt.Fprintln(f, key)
	closeErr := f.Close()
	if writeErr != nil {
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	// Publish the fully written 0600 file without replacing another process's key.
	if err := os.Link(f.Name(), path); errors.Is(err, os.ErrExist) {
		return read()
	} else if err != nil {
		return "", err
	}
	return key, nil
}

func run(path string) error {
	c, err := config.Load(path)
	if err != nil {
		return err
	}
	key, err := apiKey()
	if err != nil {
		return err
	}
	db, err := storage.Open(c.Database, c.Settings, c.Rules)
	if err != nil {
		return err
	}
	defer db.Close()
	hub := api.NewHub()
	gw, err := proxy.New(db, hub.Publish, c.ProxyListen, c.ManagementListen)
	if err != nil {
		return err
	}
	management := &api.Server{
		DB: db, Gateway: gw, Hub: hub, Key: key,
		Simulator: api.LocalSimulator(c.ProxyListen), Dashboard: "dashboard/dist",
	}
	proxyListener, err := net.Listen("tcp", c.ProxyListen)
	if err != nil {
		return err
	}
	defer proxyListener.Close()
	adminListener, err := net.Listen("tcp", c.ManagementListen)
	if err != nil {
		return err
	}
	defer adminListener.Close()
	p := &http.Server{
		Handler: gw, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	a := &http.Server{
		Handler: management.Handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	exit := make(chan error, 2)
	go func() { exit <- p.Serve(proxyListener) }()
	go func() { exit <- a.Serve(adminListener) }()
	log.Printf("Axiom proxy http://%s | management http://%s", c.ProxyListen, c.ManagementListen)
	select {
	case <-ctx.Done():
	case err = <-exit:
	}
	hub.Close()
	stop, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	if e := p.Shutdown(stop); e != nil {
		p.Close()
	}
	if e := a.Shutdown(stop); e != nil {
		a.Close()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func main() {
	path := flag.String("config", "config.yaml", "path to YAML configuration")
	flag.Parse()
	if err := run(*path); err != nil {
		log.Fatal(err)
	}
}
