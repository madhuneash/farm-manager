package main

import (
	"context"
	"net"
	"os"
	"runtime"
	"strings"
	"time"
)

// Android has no /etc/resolv.conf, so Go's own resolver (used because the engine is built without cgo)
// would ask a DNS server on [::1]:53 that isn't there, and every lookup (weather, place search,
// Pl@ntNet, the AI provider) would fail. The app passes the phone's DNS servers in FARM_DNS; when those
// don't answer, the public resolvers below are tried. Only host names are sent to them.
var fallbackDNS = []string{"1.1.1.1", "8.8.8.8"}

func useDNSServers(env string) bool {
	// Only Android (and the Linux build used on the emulator) lack the file; Windows and macOS have their own resolver.
	if runtime.GOOS != "android" && runtime.GOOS != "linux" {
		return false
	}
	if _, err := os.Stat("/etc/resolv.conf"); err == nil {
		return false
	}
	servers := dnsServers(env)
	d := &net.Dialer{Timeout: 4 * time.Second}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var last error
			for _, s := range servers {
				c, err := d.DialContext(ctx, network, s)
				if err == nil {
					return c, nil
				}
				last = err
			}
			return nil, last
		},
	}
	return true
}

// dnsServers turns "10.0.0.1, fe80::1%wlan0" into host:port pairs, the phone's servers first.
func dnsServers(env string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range append(strings.Split(env, ","), fallbackDNS...) {
		s = strings.TrimSpace(s)
		if s == "" || net.ParseIP(strings.SplitN(s, "%", 2)[0]) == nil {
			continue
		}
		hp := net.JoinHostPort(s, "53")
		if !seen[hp] {
			seen[hp] = true
			out = append(out, hp)
		}
	}
	return out
}
