package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/mcp"
	"sheetsmith/internal/userdata"
)

// Local MCP server (Settings › MCP Server). When enabled, AI clients can
// read and edit the open sheet through the tools in app_mcp_tools.go;
// changes show in the window and can be undone. It is off by default, needs
// a bearer token and listens on 127.0.0.1 unless the user picks another
// listen address (such as 0.0.0.0) to let other machines on the network in.

// DefaultMCPPort is the port used until the user picks another.
const DefaultMCPPort = 7345

// DefaultMCPHost is the listen address used until the user picks another:
// this computer only.
const DefaultMCPHost = "127.0.0.1"

// mcpConfig is mcp.json in the config directory.
type mcpConfig struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host,omitempty"`
	Port    int    `json:"port"`
	Token   string `json:"token"`
}

// MCPStatus is what Settings shows.
type MCPStatus struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	// Network is true when other machines can connect (Host isn't loopback).
	Network bool `json:"network"`
	// URL is the address to use on this computer; NetworkURLs are the ones
	// other machines can use (empty unless Network).
	URL         string   `json:"url"`
	NetworkURLs []string `json:"networkUrls"`
	// Addresses suggests listen addresses: loopback, all interfaces and
	// this computer's own IPs.
	Addresses []string `json:"addresses"`
	Token     string   `json:"token"`
	Error     string   `json:"error,omitempty"`
	Tools     int      `json:"tools"`
}

type mcpState struct {
	mu  sync.Mutex
	cfg mcpConfig
	ln  *mcp.Listener
	err error
}

func newToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func mcpURL(host string, port int) string {
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/mcp"
}

// normalizeMCPHost checks a listen address typed in Settings: an IP address
// of this computer, 0.0.0.0 / :: for all of them, or localhost. Empty means
// the default.
func normalizeMCPHost(h string) (string, error) {
	h = strings.Trim(strings.TrimSpace(h), "[]")
	switch {
	case h == "":
		return DefaultMCPHost, nil
	case strings.EqualFold(h, "localhost"):
		return "localhost", nil
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return "", fmt.Errorf("listen address %q isn't an IP address (use 127.0.0.1 for this computer only, 0.0.0.0 for all networks, or one of this computer's addresses)", h)
	}
	if ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
		return "", fmt.Errorf("listen address %s can't be used", h)
	}
	return ip.String(), nil
}

func isWildcard(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsUnspecified()
}

// localIPs lists this computer's addresses that other machines can reach
// (no loopback; IPv6 link-local ones need a zone, so they're left out),
// IPv4 first.
func localIPs() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var v4, v6 []net.IP
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() || n.IP.IsMulticast() {
			continue
		}
		if n.IP.To4() != nil {
			v4 = append(v4, n.IP)
		} else {
			v6 = append(v6, n.IP)
		}
	}
	return append(v4, v6...)
}

// mcpURLs gives the URL to use on this computer and the ones other machines
// can use for a server listening on host.
func mcpURLs(host string, port int) (local string, network []string) {
	switch {
	case mcp.IsLoopback(host):
		return mcpURL(host, port), nil
	case isWildcard(host):
		v6 := net.ParseIP(host).To4() == nil // "::" also takes IPv4 on Linux
		for _, ip := range localIPs() {
			if ip.To4() != nil || v6 {
				network = append(network, mcpURL(ip.String(), port))
			}
		}
		return mcpURL(DefaultMCPHost, port), network
	default:
		u := mcpURL(host, port)
		return u, []string{u}
	}
}

// mcpAllowHost accepts the names other machines use to reach a server on
// the network: IP addresses (DNS rebinding needs a domain name) and this
// computer's host name, with or without ".local" (mDNS).
func mcpAllowHost(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	name, err := os.Hostname()
	if err != nil || name == "" {
		return false
	}
	short, _, _ := strings.Cut(name, ".")
	return slices.ContainsFunc([]string{name, short, short + ".local"}, func(n string) bool { return strings.EqualFold(n, h) })
}

// startMCP loads mcp.json and starts the server if it was left enabled.
func (a *App) startMCP() {
	m := &a.mcp
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := userdata.LoadOrSetAside("mcp", &m.cfg); err != nil {
		applog.Warnf("mcp: %v", err)
	}
	if m.cfg.Port <= 0 || m.cfg.Port > 65535 {
		m.cfg.Port = DefaultMCPPort
	}
	if h, err := normalizeMCPHost(m.cfg.Host); err != nil {
		applog.Warnf("mcp: %v; using %s", err, DefaultMCPHost)
		m.cfg.Host = DefaultMCPHost
	} else {
		m.cfg.Host = h
	}
	if m.cfg.Enabled {
		a.listenMCPLocked()
	}
}

// stopMCP stops the server (on quit).
func (a *App) stopMCP() {
	m := &a.mcp
	m.mu.Lock()
	defer m.mu.Unlock()
	a.closeMCPLocked()
}

func (a *App) listenMCPLocked() {
	m := &a.mcp
	a.closeMCPLocked()
	if m.cfg.Token == "" {
		m.cfg.Token = newToken()
		if err := userdata.Save("mcp", m.cfg); err != nil {
			applog.Errorf("mcp: saving the token failed: %v", err)
		}
	}
	srv := a.newMCPServer(m.cfg.Token)
	network := !mcp.IsLoopback(m.cfg.Host)
	if network {
		srv.AllowHost = mcpAllowHost
	}
	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	ln, err := mcp.Listen(addr, srv)
	if err != nil {
		m.err = fmt.Errorf("couldn't start on %s: %w", addr, err)
		applog.Errorf("mcp: %v", m.err)
		return
	}
	m.ln, m.err = ln, nil
	applog.Infof("mcp: listening on %s", mcpURL(m.cfg.Host, m.cfg.Port))
	if network {
		applog.Warnf("mcp: other machines on the network can connect (with the token)")
	}
}

func (a *App) closeMCPLocked() {
	m := &a.mcp
	if m.ln == nil {
		return
	}
	if err := m.ln.Close(); err != nil {
		applog.Warnf("mcp: stopping: %v", err)
	}
	m.ln = nil
	applog.Infof("mcp: stopped")
}

func (a *App) mcpStatusLocked() MCPStatus {
	m := &a.mcp
	local, network := mcpURLs(m.cfg.Host, m.cfg.Port)
	s := MCPStatus{
		Enabled: m.cfg.Enabled, Running: m.ln != nil,
		Host: m.cfg.Host, Port: m.cfg.Port, Network: !mcp.IsLoopback(m.cfg.Host),
		URL: local, NetworkURLs: network, Addresses: []string{DefaultMCPHost, "0.0.0.0", "::"},
		Token: m.cfg.Token, Tools: len(a.mcpTools()),
	}
	if s.NetworkURLs == nil {
		s.NetworkURLs = []string{}
	}
	for _, ip := range localIPs() {
		s.Addresses = append(s.Addresses, ip.String())
	}
	if m.err != nil && m.cfg.Enabled {
		s.Error = m.err.Error()
	}
	return s
}

// MCPStatus reports whether the MCP server is running, and how to connect.
func (a *App) MCPStatus() MCPStatus {
	a.mcp.mu.Lock()
	defer a.mcp.mu.Unlock()
	return a.mcpStatusLocked()
}

// SetMCP turns the MCP server on or off and sets its listen address and
// port. host is an IP address ("" or 127.0.0.1 for this computer only,
// 0.0.0.0 to let other machines on the network connect). The choice is
// saved, so the server starts with the app next time.
func (a *App) SetMCP(enabled bool, host string, port int) (MCPStatus, error) {
	m := &a.mcp
	m.mu.Lock()
	defer m.mu.Unlock()
	if port < 1024 || port > 65535 {
		return a.mcpStatusLocked(), fmt.Errorf("port must be between 1024 and 65535")
	}
	host, err := normalizeMCPHost(host)
	if err != nil {
		return a.mcpStatusLocked(), err
	}
	changed := port != m.cfg.Port || host != m.cfg.Host || enabled != m.cfg.Enabled
	m.cfg.Enabled, m.cfg.Host, m.cfg.Port = enabled, host, port
	if err := userdata.Save("mcp", m.cfg); err != nil {
		return a.mcpStatusLocked(), err
	}
	switch {
	case !enabled:
		a.closeMCPLocked()
		m.err = nil
	case changed || m.ln == nil:
		a.listenMCPLocked()
	}
	return a.mcpStatusLocked(), nil
}

// RegenerateMCPToken replaces the token; clients must be updated with the
// new one. A running server switches to it at once.
func (a *App) RegenerateMCPToken() (MCPStatus, error) {
	m := &a.mcp
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.Token = newToken()
	if err := userdata.Save("mcp", m.cfg); err != nil {
		return a.mcpStatusLocked(), err
	}
	if m.ln != nil {
		a.listenMCPLocked()
	}
	applog.Infof("mcp: token regenerated")
	return a.mcpStatusLocked(), nil
}
