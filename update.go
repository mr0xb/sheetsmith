package main

import (
	"errors"
	"os"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/updates"
)

// CheckForUpdates asks GitHub for the latest release and compares it with
// this build. It runs only when the user picks Help › Check for Updates…
// (or the button in About); nothing checks automatically. The request
// sends no user data, only a "Sheetsmith/<version>" User-Agent.
//
// SHEETSMITH_UPDATE_URL points the check at another server that serves the
// same JSON as GitHub's releases/latest endpoint (for testing).
func (a *App) CheckForUpdates() (updates.Result, error) {
	c := &updates.Client{URL: os.Getenv("SHEETSMITH_UPDATE_URL"), UserAgent: "Sheetsmith/" + version}
	applog.Infof("Checking for updates (running %s)", version)
	res, err := c.Check(a.runCtx(), version)
	switch {
	case err != nil:
		applog.Warnf("Update check failed: %v", err)
	case res.Available:
		applog.Infof("Update available: %s (running %s) at %s", res.Latest, version, res.URL)
	case res.Ahead:
		applog.Infof("No update: running %s, newer than the latest release %s", version, res.Latest)
	default:
		applog.Infof("Up to date: %s is the latest release", res.Latest)
	}
	if err != nil {
		return res, errors.New(updates.Message(err))
	}
	return res, nil
}
