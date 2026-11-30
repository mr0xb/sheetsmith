package main

import (
	"os"
	"testing"
)

func TestNormalizeMCPHost(t *testing.T) {
	for in, want := range map[string]string{"": DefaultMCPHost, " 127.0.0.1 ": "127.0.0.1", "0.0.0.0": "0.0.0.0", "[::]": "::", "LocalHost": "localhost", "192.168.001.5": ""} {
		got, err := normalizeMCPHost(in)
		if want == "" {
			if err == nil {
				t.Errorf("%q accepted as %q", in, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"example.com", "224.0.0.1", "255.255.255.255", "1.2.3"} {
		if _, err := normalizeMCPHost(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestMCPURLs(t *testing.T) {
	if l, n := mcpURLs("127.0.0.1", 7345); l != "http://127.0.0.1:7345/mcp" || n != nil {
		t.Errorf("loopback: %q %v", l, n)
	}
	if l, n := mcpURLs("192.168.1.5", 7345); l != "http://192.168.1.5:7345/mcp" || len(n) != 1 || n[0] != l {
		t.Errorf("one address: %q %v", l, n)
	}
	if l, _ := mcpURLs("0.0.0.0", 7345); l != "http://127.0.0.1:7345/mcp" {
		t.Errorf("wildcard local URL %q", l)
	}
	if l, _ := mcpURLs("::1", 7345); l != "http://[::1]:7345/mcp" {
		t.Errorf("ipv6 loopback %q", l)
	}
}

func TestMCPAllowHost(t *testing.T) {
	name, _ := os.Hostname()
	for h, want := range map[string]bool{"192.168.1.5": true, "fe80::1": true, "evil.example": false, name: name != ""} {
		if mcpAllowHost(h) != want {
			t.Errorf("mcpAllowHost(%q) = %v", h, !want)
		}
	}
}
