//go:build windows

package autosave

import "os"

// processAlive reports whether a process with this ID exists. On Windows,
// FindProcess opens the process and fails when there is none.
func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	p.Release()
	return true
}
