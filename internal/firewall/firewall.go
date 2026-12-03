package firewall

import (
	"errors"
	"net"
	"net/netip"
)

func Canonical(ip string) (string, error) {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Zone() != "" {
		return "", errors.New("enter a valid IPv4 or IPv6 address")
	}
	return a.Unmap().String(), nil
}

func Peer(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip, err := Canonical(host)
	if err != nil {
		return host
	}
	return ip
}
