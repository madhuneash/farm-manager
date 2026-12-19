package assistant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// DefaultPort is where the assistant tools listen.
const DefaultPort = 8432

// ListenAddress returns the address for a "listen" setting:
// "local" is 127.0.0.1 on any system; "wsl" is the Windows side of WSL's private network (empty until WSL
// has started). Anything else is refused, so a typo never opens a wider address.
func ListenAddress(setting string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "local":
		return "127.0.0.1", nil
	case "wsl":
		if runtime.GOOS != "windows" {
			return "", errors.New(`listen "wsl" is only for Windows; use "local"`)
		}
		return wslAddress(), nil
	}
	return "", fmt.Errorf(`assistant listen must be "wsl" or "local", not %q`, setting)
}

// wslAddress asks Windows for the address of its "vEthernet (WSL...)" adapter, and checks it is a private
// address on this computer.
func wslAddress() string {
	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-NetIPAddress -AddressFamily IPv4 -InterfaceAlias 'vEthernet (WSL*' -ErrorAction SilentlyContinue | Select-Object -First 1).IPAddress").Output()
	if err != nil {
		return ""
	}
	ip := net.ParseIP(strings.TrimSpace(string(out)))
	if ip == nil || ip.To4() == nil || !ip.IsPrivate() || !onThisComputer(ip) {
		return ""
	}
	return ip.String()
}

func onThisComputer(ip net.IP) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// Start serves the tools on the setting's address and port, waiting for the address to appear
// (WSL's network exists only after WSL starts). It returns at once; the server stops with ctx.
func (s *Server) Start(ctx context.Context, setting string, port int, log *slog.Logger) error {
	if _, err := ListenAddress(setting); err != nil {
		return err
	}
	go func() {
		for {
			host, _ := ListenAddress(setting)
			if host != "" {
				srv := &http.Server{Addr: net.JoinHostPort(host, fmt.Sprint(port)), Handler: s,
					ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second}
				ln, err := net.Listen("tcp", srv.Addr)
				if err == nil {
					log.Info("assistant tools listening", "addr", srv.Addr)
					go func() { <-ctx.Done(); _ = srv.Close() }()
					_ = srv.Serve(ln)
					return
				}
				log.Warn("assistant tools: cannot listen yet", "addr", srv.Addr, "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	}()
	return nil
}
