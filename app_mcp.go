package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"sync"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/mcp"
	"sheetsmith/internal/userdata"
)

// Local MCP server (Settings › MCP Server). When enabled, AI clients on this
// computer can read and edit the open sheet through the tools in
// app_mcp_tools.go; changes show in the window and can be undone. It is off
// by default, listens on 127.0.0.1 only and needs a bearer token.

// DefaultMCPPort is the port used until the user picks another.
const DefaultMCPPort = 7345

// mcpConfig is mcp.json in the config directory.
type mcpConfig struct {
	Enabled bool   `json:"enabled"`
	Port    int    `json:"port"`
	Token   string `json:"token"`
}

// MCPStatus is what Settings shows.
type MCPStatus struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	URL     string `json:"url"`
	Token   string `json:"token"`
	Error   string `json:"error,omitempty"`
	Tools   int    `json:"tools"`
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

func mcpURL(port int) string {
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/mcp"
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
	ln, err := mcp.Listen(net.JoinHostPort("127.0.0.1", strconv.Itoa(m.cfg.Port)), srv)
	if err != nil {
		m.err = fmt.Errorf("couldn't start on port %d: %w", m.cfg.Port, err)
		applog.Errorf("mcp: %v", m.err)
		return
	}
	m.ln, m.err = ln, nil
	applog.Infof("mcp: listening on %s", mcpURL(m.cfg.Port))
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
	s := MCPStatus{Enabled: m.cfg.Enabled, Running: m.ln != nil, Port: m.cfg.Port, URL: mcpURL(m.cfg.Port), Token: m.cfg.Token, Tools: len(a.mcpTools())}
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

// SetMCP turns the MCP server on or off and sets its port. The choice is
// saved, so the server starts with the app next time.
func (a *App) SetMCP(enabled bool, port int) (MCPStatus, error) {
	m := &a.mcp
	m.mu.Lock()
	defer m.mu.Unlock()
	if port < 1024 || port > 65535 {
		return a.mcpStatusLocked(), fmt.Errorf("port must be between 1024 and 65535")
	}
	changed := port != m.cfg.Port || enabled != m.cfg.Enabled
	m.cfg.Enabled, m.cfg.Port = enabled, port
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
