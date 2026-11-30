package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/applog"
	"sheetsmith/internal/document"
	"sheetsmith/internal/editor"
	"sheetsmith/internal/export"
	"sheetsmith/internal/formats"
	"sheetsmith/internal/importer"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
	"sheetsmith/internal/presets"
	"sheetsmith/internal/printing"
	"sheetsmith/internal/render"
	"sheetsmith/internal/userdata"
)

// App is the Wails binding layer. It is deliberately thin: every method
// either shows a native dialog or forwards to the editor, which holds all
// application logic. Exported methods become JS functions on
// window.go.main.App (see frontend/src/lib/api.ts).
type App struct {
	ctx context.Context
	ed  *editor.Editor
	// emit sends an event to the frontend. Swappable so the app can run
	// outside Wails (see browserdev.go).
	emit func(name string, data ...any)
	// settingsMu serializes settings.json writes (each call runs on its own goroutine).
	settingsMu sync.Mutex
	// autosave copies unsaved work to the config folder (app_autosave.go).
	autosave autosaveLoop
	// mcp is the optional local MCP server (app_mcp.go).
	mcp mcpState
}

// NewApp creates the application.
func NewApp() *App {
	a := &App{}
	a.emit = func(name string, data ...any) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, name, data...)
		}
	}
	a.ed = editor.New(func() { a.emit("sources-changed") })
	a.streamLogs()
	loadUserTemplates()
	a.startAutosave()
	a.startMCP()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	applog.Infof("Sheetsmith %s (build %s) on %s/%s", version, buildNumber, goruntime.GOOS, goruntime.GOARCH)
}

// streamLogs sends every new log entry to the UI's debug console as a "log"
// event, and routes the standard log package into the same log. Events are
// emitted from one goroutine so that logging from inside Wails (or from an
// emit) never re-enters EventsEmit; if the queue is full the entry is still
// in the backlog that Logs returns.
func (a *App) streamLogs() {
	log.SetFlags(0)
	log.SetOutput(applog.Default.Writer(applog.Info, "go"))
	queue := make(chan applog.Entry, 512)
	applog.Default.SetSink(func(e applog.Entry) {
		select {
		case queue <- e:
		default:
		}
	})
	go func() {
		for e := range queue {
			a.emit("log", e)
		}
	}()
}

// Logs returns the recent backend log entries, oldest first, for the debug
// console's backlog. New entries arrive as "log" events.
func (a *App) Logs() []applog.Entry { return applog.Default.Entries() }

// runCtx is the context for long-running work. It falls back to
// context.Background() in browser dev mode, where Wails never sets a.ctx.
func (a *App) runCtx() context.Context {
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}

// beforeClose asks before discarding unsaved work.
func (a *App) beforeClose(ctx context.Context) bool {
	if !a.ed.State().Dirty {
		return false
	}
	res, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "Unsaved changes",
		Message:       "Quit without saving your sheet?",
		Buttons:       []string{"Quit", "Cancel"},
		DefaultButton: "Cancel",
		CancelButton:  "Cancel",
	})
	return err != nil || (res != "Quit" && res != "Yes")
}

// ---- Capabilities: everything the UI needs to build itself ----

// Capabilities lists every registered plugin. The UI builds menus, file
// filters and control panels from this, so new plugins appear automatically.
type Capabilities struct {
	Formats     []formats.Info    `json:"formats"`
	Adjustments []adjust.Info     `json:"adjustments"`
	Layouts     []layout.Info     `json:"layouts"`
	Pages       []layout.PageSize `json:"pages"`
	Exporters   []export.Info     `json:"exporters"`
	Transform   []params.Spec     `json:"transform"`
	Platform    string            `json:"platform"`
}

func (a *App) Capabilities() Capabilities {
	return Capabilities{
		Formats:     formats.All(),
		Adjustments: adjust.All(),
		Layouts:     layout.All(),
		Pages:       layout.Pages(),
		Exporters:   export.All(),
		Transform:   render.TransformSpecs(),
		Platform:    goruntime.GOOS,
	}
}

// ---- Document ----

func (a *App) State() editor.View       { return a.ed.State() }
func (a *App) NewDocument() editor.View { return a.ed.NewDocument() }
func (a *App) Undo() editor.View        { return a.ed.Undo() }
func (a *App) Redo() editor.View        { return a.ed.Redo() }

var projectFilter = []runtime.FileFilter{{DisplayName: "Sheetsmith project (*.sheetsmith)", Pattern: "*." + document.FileExtension}}

// OpenProject shows an open dialog. Cancelling returns the current state.
func (a *App) OpenProject() (editor.View, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Open sheet", Filters: projectFilter})
	if err != nil || path == "" {
		return a.ed.State(), err
	}
	return a.ed.Open(path)
}

// SaveProject saves to the current file, asking for a name the first time.
func (a *App) SaveProject() (editor.View, error) {
	if a.ed.State().FilePath == "" {
		return a.SaveProjectAs()
	}
	return a.ed.Save("")
}

// SaveProjectAs always asks for a file name.
func (a *App) SaveProjectAs() (editor.View, error) {
	cur := a.ed.State().FilePath
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save sheet",
		DefaultFilename: nameOr(cur, "Untitled") + "." + document.FileExtension,
		Filters:         projectFilter,
	})
	if err != nil || path == "" {
		return a.ed.State(), err
	}
	return a.ed.Save(path)
}

// ---- Import ----

// ImportDialog lets the user pick image files. They fill empty cells from
// startCell on (-1 = the first empty one), preferring page, the one the user
// is looking at (-1 = none).
func (a *App) ImportDialog(startCell, page int) (editor.ImportResult, error) {
	exts := formats.Extensions()
	pats := make([]string, len(exts))
	for i, e := range exts {
		pats[i] = "*." + e
	}
	filters := []runtime.FileFilter{{DisplayName: "All supported images", Pattern: strings.Join(pats, ";")}}
	for _, f := range formats.All() {
		p := make([]string, len(f.Extensions))
		for i, e := range f.Extensions {
			p[i] = "*." + e
		}
		filters = append(filters, runtime.FileFilter{DisplayName: f.Name, Pattern: strings.Join(p, ";")})
	}
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Import images", Filters: filters})
	if err != nil || len(paths) == 0 {
		return editor.ImportResult{View: a.ed.State()}, err
	}
	return a.importFiles(paths, startCell, page), nil
}

// ImportData imports image bytes pasted from the clipboard (base64). The
// file is kept in the user's data folder so saved projects can find it. It
// goes on page (the one the user is looking at) if there's room.
func (a *App) ImportData(name, dataBase64 string, page int) (editor.ImportResult, error) {
	data, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return editor.ImportResult{View: a.ed.State()}, fmt.Errorf("couldn't read the pasted image: %w", err)
	}
	p, err := importer.SaveData(name, data)
	if err != nil {
		return editor.ImportResult{View: a.ed.State()}, err
	}
	return a.importFiles([]string{p}, -1, page), nil
}

// ImportURL downloads an image from the web and imports it onto page (the
// one the user is looking at) if there's room.
func (a *App) ImportURL(url string, page int) (editor.ImportResult, error) {
	p, err := importer.Download(a.runCtx(), url)
	if err != nil {
		applog.Warnf("import: download failed: %v", err)
		return editor.ImportResult{View: a.ed.State()}, err
	}
	return a.importFiles([]string{p}, -1, page), nil
}

// ImportPaths imports files dropped onto the window.
func (a *App) ImportPaths(paths []string, startCell int) editor.ImportResult {
	return a.importFiles(paths, startCell, -1)
}

func (a *App) importFiles(paths []string, startCell, page int) editor.ImportResult {
	res := a.ed.ImportOnPage(paths, startCell, page)
	applog.Infof("import: added %d of %d file(s)", len(res.Added), len(paths))
	for _, s := range res.Skipped {
		applog.Warnf("import: skipped %s", s)
	}
	return res
}

// ---- Edits (continuous=true while a slider is being dragged) ----

func (a *App) SetPage(p layout.Page, continuous bool) (editor.View, error) {
	return a.ed.SetPage(p, editor.Change{Continuous: continuous})
}

func (a *App) SetLayout(cfg document.LayoutConfig, continuous bool) (editor.View, error) {
	return a.ed.SetLayout(cfg, editor.Change{Continuous: continuous})
}

func (a *App) SetTransform(id string, v params.Values, continuous bool) (editor.View, error) {
	return a.ed.SetTransform(id, v, editor.Change{Continuous: continuous})
}

func (a *App) SetAdjustments(id string, stack []adjust.Instance, continuous bool) (editor.View, error) {
	return a.ed.SetAdjustments(id, stack, editor.Change{Continuous: continuous})
}

// NewAdjustment returns a default instance of an adjustment type.
func (a *App) NewAdjustment(typ string) (adjust.Instance, error) { return adjust.NewInstance(typ) }

func (a *App) Rename(id, name string) (editor.View, error) { return a.ed.Rename(id, name) }
func (a *App) MoveSticker(id string, cell int) (editor.View, error) {
	return a.ed.MoveSticker(id, cell)
}
func (a *App) RemoveStickers(ids []string) (editor.View, error) { return a.ed.RemoveStickers(ids) }

// Duplicate copies a sticker onto page, the one the user is looking at (-1 =
// the sticker's own page), or with fill into every empty cell.
func (a *App) Duplicate(id string, fill bool, page int) (editor.View, error) {
	return a.ed.DuplicateOnPage(id, fill, page)
}
func (a *App) AutoArrange() (editor.View, error) { return a.ed.AutoArrange() }
func (a *App) CopySettings(from string, to []string, transform, adjustments bool) (editor.View, error) {
	return a.ed.CopySettings(from, to, transform, adjustments)
}

// ---- Output ----

// Export asks for a file name and writes the sheet(s). Single-page formats
// write one file per page (name-1.png, name-2.png...). Returns the files
// written (none if cancelled) and any warnings. Emits "export-progress".
func (a *App) Export(exporterID string, v params.Values) (editor.ExportResult, error) {
	ex, ok := export.Get(exporterID)
	if !ok {
		return editor.ExportResult{}, fmt.Errorf("unknown exporter %q", exporterID)
	}
	info := ex.Info()
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export " + info.Name,
		DefaultFilename: nameOr(a.ed.State().FilePath, "sheet") + "." + info.Extension,
		Filters:         []runtime.FileFilter{{DisplayName: info.Name, Pattern: "*." + info.Extension}},
	})
	if err != nil || path == "" {
		return editor.ExportResult{}, err
	}
	if filepath.Ext(path) == "" {
		path += "." + info.Extension
	}
	return a.exportTo(path, exporterID, v)
}

// Print exports a PDF to a temporary file and opens it in the system viewer,
// whose print dialog handles printer selection, paper and scaling.
// Make sure "Actual size" / 100% scale is chosen when printing.
// This is the fallback where direct printing (PrintTo) isn't available.
func (a *App) Print(v params.Values) (editor.ExportResult, error) {
	path, err := printTempPath()
	if err != nil {
		return editor.ExportResult{}, err
	}
	res, err := a.exportTo(path, "pdf", v)
	if err != nil {
		os.Remove(path)
		return res, err
	}
	if err := openWithSystem(path); err != nil {
		applog.Errorf("print: couldn't open the PDF viewer: %v", err)
		return res, err
	}
	applog.Infof("print: opened %s in the system PDF viewer", path)
	return res, nil // the viewer needs the file, so it stays in the temp dir
}

// Printers lists the printers available for direct printing. The list is
// empty where CUPS isn't installed (Windows); the UI then offers only
// opening the PDF in the system viewer.
func (a *App) Printers() ([]printing.Printer, error) {
	if !printing.Available() {
		applog.Infof("print: lp/lpstat not found, so direct printing is unavailable")
		return []printing.Printer{}, nil
	}
	list, err := printing.List(a.runCtx())
	if err != nil {
		applog.Warnf("print: listing printers failed: %v", err)
		return nil, err
	}
	applog.Debugf("print: found %d printer(s)", len(list))
	return list, nil
}

// PrintResult reports a job sent with PrintTo.
type PrintResult struct {
	Job      string   `json:"job"` // CUPS job ID, e.g. "Office-42"
	Warnings []string `json:"warnings"`
}

// PrintTo renders the sheet as a PDF and sends it straight to a printer at
// 100% scale, on paper matching the document's page size.
func (a *App) PrintTo(printer string, copies int, v params.Values) (PrintResult, error) {
	path, err := printTempPath()
	if err != nil {
		return PrintResult{}, err
	}
	defer os.Remove(path) // by then lp has copied it into the print spool
	res, err := a.exportTo(path, "pdf", v)
	if err != nil {
		return PrintResult{Warnings: res.Warnings}, err
	}
	st := a.ed.State()
	job, err := printing.Print(a.runCtx(), path, printing.Options{
		Printer: printer,
		Copies:  copies,
		Title:   "Sheetsmith - " + nameOr(st.FilePath, "Untitled"),
		Media:   printing.MediaFor(st.Page.SizeID),
	})
	if err != nil {
		applog.Errorf("print: %s: %v", printer, err)
	} else {
		applog.Infof("print: sent %d copy(s) to %s as job %s", max(copies, 1), printer, job)
	}
	return PrintResult{Job: job, Warnings: res.Warnings}, err
}

// printTempPath reserves a unique PDF path in the temp directory.
func printTempPath() (string, error) {
	dir := filepath.Join(os.TempDir(), "sheetsmith")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "print-*.pdf")
	if err != nil {
		return "", err
	}
	f.Close()
	return f.Name(), nil
}

// ---- Settings ----

// LoadSettings returns the UI preferences from settings.json in the config
// directory (~/.config/sheetsmith on Linux), or nil before the first save.
// The frontend owns their shape (see Prefs in frontend/src/lib/state.svelte.ts).
func (a *App) LoadSettings() (map[string]any, error) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	var s map[string]any
	if err := userdata.LoadOrSetAside("settings", &s); err != nil {
		applog.Warnf("settings: %v", err)
		return nil, err
	}
	if s == nil {
		applog.Infof("settings: no settings.json yet")
	}
	return s, nil
}

// SaveSettings writes the UI preferences to settings.json.
func (a *App) SaveSettings(s map[string]any) error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if err := userdata.Save("settings", s); err != nil {
		applog.Errorf("settings: save failed: %v", err)
		return err
	}
	applog.Debugf("settings: saved")
	return nil
}

// ShowInFolder opens the folder containing a file.
func (a *App) ShowInFolder(path string) error { return openWithSystem(filepath.Dir(path)) }

func (a *App) exportTo(path, exporterID string, v params.Values) (editor.ExportResult, error) {
	var res editor.ExportResult
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	open := func(page int) (io.WriteCloser, error) {
		p := path
		if page > 0 || a.ed.State().Pages > 1 && !isMultiPage(exporterID) {
			p = fmt.Sprintf("%s-%d%s", stem, page+1, ext)
		}
		f, err := os.Create(p)
		if err == nil {
			res.Paths = append(res.Paths, p)
		}
		return f, err
	}
	progress := func(done, total int) {
		a.emit("export-progress", map[string]int{"done": done, "total": total})
	}
	start := time.Now()
	applog.Debugf("export: %s to %s, options %v", exporterID, path, v)
	rep, err := a.ed.Export(a.runCtx(), exporterID, v, open, progress)
	res.Warnings, res.Notes = rep.Warnings, rep.Notes
	for _, w := range rep.Warnings {
		applog.Warnf("export: %s", w)
	}
	if err != nil {
		applog.Errorf("export: %s failed after %v: %v", exporterID, time.Since(start).Round(time.Millisecond), err)
		for _, p := range res.Paths {
			os.Remove(p)
		}
		res.Paths = nil
		return res, err
	}
	applog.Infof("export: %s, %d file(s) in %v: %s", exporterID, len(res.Paths), time.Since(start).Round(time.Millisecond), strings.Join(res.Paths, ", "))
	return res, nil
}

func isMultiPage(exporterID string) bool {
	ex, ok := export.Get(exporterID)
	return ok && ex.Info().MultiPage
}

// ---- Pages & per-sticker size/position ----

func (a *App) AddPage() (editor.View, error)            { return a.ed.AddPage() }
func (a *App) RemovePage(page int) (editor.View, error) { return a.ed.RemovePage(page) }
func (a *App) RemoveEmptyPages() (editor.View, error)   { return a.ed.RemoveEmptyPages() }
func (a *App) SetStickerSize(id string, w, h float64, continuous bool) (editor.View, error) {
	return a.ed.SetStickerSize(id, w, h, editor.Change{Continuous: continuous})
}
func (a *App) SetStickerPos(id string, x, y float64, page int, continuous bool) (editor.View, error) {
	return a.ed.SetStickerPos(id, x, y, page, editor.Change{Continuous: continuous})
}

// ---- Presets ----

func (a *App) ListPresets() []presets.Preset { return presets.List() }

func (a *App) SavePreset(name string, stack []adjust.Instance) ([]presets.Preset, error) {
	return presets.List(), presets.Save(name, stack)
}

func (a *App) DeletePreset(name string) ([]presets.Preset, error) {
	err := presets.Delete(name)
	return presets.List(), err
}

// ApplyPreset puts a preset's adjustments on stickers, replacing their stack
// or adding to it.
func (a *App) ApplyPreset(ids []string, name string, appendTo bool) (editor.View, error) {
	stack, err := presets.Get(name)
	if err != nil {
		return a.ed.State(), err
	}
	return a.ed.ApplyAdjustments(ids, stack, appendTo)
}

// ---- Label templates ----

// SaveTemplate stores the current custom label measurements under a name and
// selects it. Returns refreshed capabilities (the template list changed).
func (a *App) SaveTemplate(name string) (Capabilities, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return a.Capabilities(), fmt.Errorf("give the template a name")
	}
	st := a.ed.State()
	if st.Layout.Type != "labels" {
		return a.Capabilities(), fmt.Errorf("switch the layout to Label sheet template first")
	}
	t := layout.TemplateFromValues(st.Layout.Values)
	if err := t.Validate(st.PageW, st.PageH); err != nil {
		return a.Capabilities(), err
	}
	t.ID, t.Name = "user-"+adjust.NewID(), name
	var ts []layout.Template
	_ = userdata.Load("templates", &ts)
	ts = append(ts, t)
	if err := userdata.Save("templates", ts); err != nil {
		return a.Capabilities(), err
	}
	layout.SetUserTemplates(ts)
	vals := st.Layout.Values.Clone()
	vals["template"] = t.ID
	_, err := a.ed.SetLayout(document.LayoutConfig{Type: "labels", Values: vals}, editor.Change{})
	return a.Capabilities(), err
}

// DeleteTemplate removes a saved label template.
func (a *App) DeleteTemplate(id string) (Capabilities, error) {
	var ts []layout.Template
	_ = userdata.Load("templates", &ts)
	kept := ts[:0]
	for _, t := range ts {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	err := userdata.Save("templates", kept)
	layout.SetUserTemplates(kept)
	return a.Capabilities(), err
}

func loadUserTemplates() {
	var ts []layout.Template
	_ = userdata.Load("templates", &ts)
	layout.SetUserTemplates(ts)
}

// PickFile shows an open dialog for one file with the given extensions
// (used by file controls, e.g. LUTs). Returns "" if cancelled.
func (a *App) PickFile(title string, exts []string) (string, error) {
	pats := make([]string, len(exts))
	for i, e := range exts {
		pats[i] = "*." + e
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: strings.Join(pats, ", "), Pattern: strings.Join(pats, ";")}},
	})
}

func openWithSystem(path string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

func nameOr(path, def string) string {
	if path == "" {
		return def
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// ---- Preview images ----

// cutHandler serves /cut/{stickerID}?k={key}: a die-cut sticker's cut line as
// SVG path data (page points), for the canvas overlay.
func (a *App) cutHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, "/cut/")
		if !ok || id == "" {
			http.NotFound(w, r)
			return
		}
		d, err := a.ed.CutPreview(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		w.Write([]byte(d))
	})
}

// previewHandler serves /preview/{stickerID}?s={pxPerPt}&k={key}. The key
// changes whenever the sticker's pixels would, so responses are cacheable.
func (a *App) previewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, "/preview/")
		if !ok || id == "" {
			http.NotFound(w, r)
			return
		}
		scale, _ := strconv.ParseFloat(r.URL.Query().Get("s"), 64)
		if scale <= 0 {
			scale = 2
		}
		b, err := a.ed.Preview(r.Context(), id, scale)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		w.Write(b)
	})
}
