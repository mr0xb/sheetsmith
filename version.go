package main

import (
	"runtime"
	"runtime/debug"
	"strings"
)

// Set at build time by the Makefile:
//
//	-ldflags "-X main.version=0.1.0 -X main.buildNumber=42"
//
// Commit and date fall back to the VCS info Go embeds when building from git.
var (
	version     = "0.1.0-dev"
	buildNumber = "dev"
	commit      = ""
	buildDate   = ""
)

// RepoURL is the project's home page.
const RepoURL = "https://github.com/mr0xb/sheetsmith"

// AboutInfo describes this build for the About window.
type AboutInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Build     string `json:"build"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	Modified  bool   `json:"modified"` // built from a working tree with uncommitted changes
	Go        string `json:"go"`
	Wails     string `json:"wails"`
	Platform  string `json:"platform"`
	RepoURL   string `json:"repoUrl"`
	Copyright string `json:"copyright"`
}

// About returns version and build information.
func (a *App) About() AboutInfo {
	info := AboutInfo{
		Name: "Sheetsmith", Version: version, Build: buildNumber, Commit: commit, Date: buildDate,
		Go: strings.TrimPrefix(runtime.Version(), "go"), Platform: runtime.GOOS + "/" + runtime.GOARCH,
		RepoURL: RepoURL, Copyright: "© 2026 mr0xb",
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if info.Commit == "" {
					info.Commit = s.Value
				}
			case "vcs.time":
				if info.Date == "" {
					info.Date = s.Value
				}
			case "vcs.modified":
				info.Modified = s.Value == "true"
			}
		}
		for _, d := range bi.Deps {
			if d.Path == "github.com/wailsapp/wails/v2" {
				info.Wails = strings.TrimPrefix(d.Version, "v")
			}
		}
	}
	if len(info.Commit) > 12 {
		info.Commit = info.Commit[:12]
	}
	return info
}
