package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Settings struct {
	Upstream  string  `json:"upstream" yaml:"upstream"`
	Rate      float64 `json:"requests_per_second" yaml:"requests_per_second"`
	Burst     int     `json:"burst" yaml:"burst"`
	Threshold int     `json:"block_threshold" yaml:"block_threshold"`
	Window    int     `json:"window_seconds" yaml:"window_seconds"`
	Block     int     `json:"block_seconds" yaml:"block_seconds"`
}

type Rule struct {
	ID       int64  `json:"id" yaml:"-"`
	Name     string `json:"name" yaml:"name"`
	Severity string `json:"severity" yaml:"severity"`
	Pattern  string `json:"pattern" yaml:"pattern"`
	Enabled  bool   `json:"enabled" yaml:"enabled"`
}

type Config struct {
	ProxyListen      string   `yaml:"proxy_listen"`
	ManagementListen string   `yaml:"management_listen"`
	Database         string   `yaml:"database"`
	Settings         Settings `yaml:"settings"`
	Rules            []Rule   `yaml:"rules"`
}

func (s Settings) Validate(listeners ...string) error {
	u, err := url.Parse(s.Upstream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("upstream must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("upstream port must be 1–65535")
	}
	for _, address := range listeners {
		host, listenPort, err := net.SplitHostPort(address)
		if err != nil || port != listenPort {
			continue
		}
		upHost := u.Hostname()
		local := strings.EqualFold(upHost, "localhost") || net.ParseIP(upHost).IsLoopback()
		localListener := net.ParseIP(host).IsLoopback() || net.ParseIP(host).IsUnspecified() || host == ""
		if strings.EqualFold(upHost, host) || (local && localListener) {
			return errors.New("upstream must be a separate service from the proxy and management listeners")
		}
	}
	if s.Rate <= 0 || s.Rate > 100000 || math.IsNaN(s.Rate) || math.IsInf(s.Rate, 0) || s.Burst < 1 || s.Burst > 100000 {
		return errors.New("rate must be greater than zero and at most 100000, and burst must be 1–100000")
	}
	if s.Threshold < 1 || s.Threshold > 10000 || s.Window < 1 || s.Window > 86400 || s.Block < 1 || s.Block > 604800 {
		return errors.New("threshold must be 1–10000, window 1–86400 seconds, and block duration 1–604800 seconds")
	}
	return nil
}

func Load(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	for _, addr := range []string{c.ProxyListen, c.ManagementListen} {
		host, port, err := net.SplitHostPort(addr)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || n < 1 || n > 65535 {
			return c, fmt.Errorf("invalid listen address %q", addr)
		}
		if addr == c.ManagementListen && !net.ParseIP(host).IsLoopback() {
			return c, errors.New("management_listen requires a loopback IP")
		}
	}
	if c.ManagementListen == c.ProxyListen || strings.TrimSpace(c.Database) == "" {
		return c, errors.New("configure distinct listeners and a database path")
	}
	return c, c.Settings.Validate(c.ProxyListen, c.ManagementListen)
}
