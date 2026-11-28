package main

import "embed"

// The built frontend (frontend/dist) and app icon are compiled into the binary.

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte
