package main

import (
	"sheetsmith/internal/applog"
	"sheetsmith/internal/themes"
)

// Themes returns the UI color themes from the themes folder in the config
// directory, writing the built-in ones there first if they are missing.
// The frontend calls it at startup and from Settings › Reload Themes.
func (a *App) Themes() themes.Result {
	res := themes.Load()
	for _, p := range res.Problems {
		applog.Warnf("themes: %s", p)
	}
	applog.Infof("themes: loaded %d from %s", len(res.Themes), res.Dir)
	return res
}

// OpenThemesFolder shows the themes folder in the file manager.
func (a *App) OpenThemesFolder() error {
	dir, err := themes.Dir()
	if err != nil {
		return err
	}
	if err := themes.WriteDefaults(dir); err != nil {
		return err
	}
	return openWithSystem(dir)
}
