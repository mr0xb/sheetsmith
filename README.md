# Sheetsmith

A desktop app for laying out images on a printable sheet (stickers, labels,
photo prints). Import images, arrange them in a grid on a paper size, adjust
each sticker independently (color, light, effects, placement), and export a
print-ready PDF with optional cut lines.

## Screenshots

![Sheetsmith 1](assets/sheetsmith_1.png)
![Sheetsmith 2](assets/sheetsmith_2.png)
![Sheetsmith 3](assets/sheetsmith_3.png)

Go + [Wails v2](https://wails.io) backend, Svelte 5 frontend. Frameless window
with a custom title bar and a Settings window (Ctrl+,) laid out like an IDE's:
a searchable tree of pages on the left (Appearance & Behavior, Editor,
Tools), the selected page on the right. Color themes: System, Dark, Light,
Nord, Dracula and Challenger Deep built in, plus any you add as JSON files
(see Themes below).

### Where your data lives

Everything per-user is in the OS config directory: `~/.config/sheetsmith` on
Linux, `~/Library/Application Support/sheetsmith` on macOS, `%AppData%\sheetsmith`
on Windows (`SHEETSMITH_CONFIG_DIR` overrides it):

| File | Contents |
| --- | --- |
| `settings.json` | Theme, units, panel layout, last exporter/printer and their options. Safe to edit by hand while the app is closed; if it can't be read it is renamed to `settings.json.bad` and defaults are used. |
| `printers.json` | Print options for each printer, including its alignment offsets. Before it exists, the print options in `settings.json` (`printValues`) are the starting point for every printer. |
| `mcp.json` | MCP server: on/off, listen address, port and access token (see MCP server below). |
| `themes/` | Color themes, one `<id>.json` each (see Themes below). The built-in ones are written here when missing; edits to them are kept. |
| `recent.json` | File › Open Recent: the last 10 projects opened or saved. |
| `presets.json`, `templates.json` | Saved adjustment presets and label templates. |
| `autosave/` | A copy of the open sheet while it has unsaved changes (see Autosave below). Removed when you save, discard the changes or quit normally. |
| `imports/` | Images pasted or downloaded into a sheet. |
| `bundles/` | Images unpacked from opened bundles, named by content so each is unpacked once. Safe to delete while the app is closed; bundles unpack again when opened. |

Older versions kept settings in the webview's own storage; they are moved into
`settings.json` on first launch. The Flatpak keeps itson `~/.var/app/io.github.mr0xb.Sheetsmith/config/sheetsmith`.

## Quick start (Fedora)

```sh
make deps        # one time: WebKitGTK + GTk dev packages (sudo)
make dev         # run with hot reload
make build       # release binary -> build/bin/sheetsmith
```

No WebKit yet? `make browserdev` runs the same UI and Go backend in your
browser at http://127.0.0.1:34115 (native dialogs are unavailable there;
drag files in once in the desktop app).

`make test` runs the Go tests; `make check` adds vet and the Svelte type check.
`make packages` builds the `.rpm` and `.deb` into `build/bin/` (with
[nfpm](https://nfpm.goreleaser.com) via `go run`), and `make flatpak` builds
`build/bin/sheetsmith.flatpak` (needs `flatpak-builder`).

### Themes

Each theme is a JSON file in the `themes/` folder of the config directory,
named `<id>.json` (lowercase letters, digits, `-` and `_`; `system` is taken).
Settings › Appearance & Behavior › Appearance › **Open Folder** opens it and **Reload** picks up changes
without restarting.

```json
{
  "name": "Gruvbox",
  "note": "shown under the name",
  "colorScheme": "dark",
  "colors": { "bg-app": "#282828", "text": "#ebdbb2", "accent": "#d79921" }
}
```

Each color sets the CSS variable `--<key>`; the full list of keys is in any
built-in file (e.g. `dark.json`). Colors left out come from the built-in Dark
or Light theme, matching `colorScheme`, so a theme can change just a few.
Values are CSS colors or shadows; `;`, braces, quotes and `url()` aren't
allowed. A file that can't be used is skipped (a bad edit to a built-in falls
back to the built-in copy), and the reason is shown in the Debug Console.
Delete a built-in's file to restore it on the next start.

### MCP server

Sheetsmith can let AI assistants on your computer (or, if you choose, on
your network) work on the open sheet through the
[Model Context Protocol](https://modelcontextprotocol.io). It is off by
default: turn it on in Settings › Tools › MCP Server. The server listens on
`http://127.0.0.1:7345/mcp` (the listen address and port can be changed)
and needs the access token shown there. Settings also shows a ready-to-paste command for Claude
Code and a JSON config for other clients:

```sh
claude mcp add --transport http sheetsmith http://127.0.0.1:7345/mcp \
  --header "Authorization: Bearer <token>"
```

The tools cover reading the sheet and the available options
(`get_document`, `get_capabilities`, `list_fonts`), looking at a page
(`render_page` returns a picture), editing (`import_images`, `add_text`,
`set_text`, `set_page`, `set_layout`, `set_transform`, `set_adjustments`,
`apply_preset`, `rename_sticker`, `move_sticker`, `set_sticker_geometry`,
`remove_stickers`, `duplicate_sticker`, `copy_settings`, `auto_arrange`,
`add_page`, `remove_page`, `undo`, `redo`) and files (`new_document`,
`open_project`, `save_project`, `export_sheet`). Printing isn't offered.

Changes appear in the window right away and each is one Undo step. Files
are only written by `save_project` and `export_sheet`. Both take absolute
paths and won't overwrite an existing file unless asked to. Opening a
project or starting a new one won't discard unsaved changes unless the
client passes `discard`. Unknown option keys are reported as errors instead
of being ignored. By default only programs on this computer can connect:
the server binds to 127.0.0.1, needs the token, and refuses requests whose
`Host`/`Origin` isn't local, so web pages can't reach it. **New Token** in
Settings revokes the old one. Each tool call is logged in the Debug Console.

**From other machines.** Set **Listen on** to `0.0.0.0` (every network, or
`::` to include IPv6) or to one of this computer's addresses, which the
field suggests. Clients on other machines then connect to
`http://<this computer's IP>:7345/mcp` with the same token; Settings lists
those URLs and fills in the Claude Code command and JSON config for the one
you pick. Requests must still carry the token, and the `Host`/`Origin` must
be an IP address or this computer's host name (`<name>` or `<name>.local`).
The connection is plain HTTP, so anyone on the network can see the token
and a connected client can read and write files as you: only do this on a
network you trust, and make a new token afterwards. You may need to open
the port in your firewall (for example
`sudo firewall-cmd --add-port=7345/tcp`). Paths given to the tools are on
the computer running Sheetsmith, not the client's.

### Installing on Linux

Each release has a `.rpm`, a `.deb` and a Flatpak bundle for x86-64, plus
the bare `sheetsmith-linux-amd64` binary. The packages add Sheetsmith to
the app menu with its icon, and open `.sheetsmith` projects from the file
manager.

| Package | Install |
| --- | --- |
| `sheetsmith-<version>-1.x86_64.rpm` (Fedora 40+, RHEL-likes, openSUSE) | `sudo dnf install ./sheetsmith-*.x86_64.rpm` |
| `sheetsmith_<version>-1_amd64.deb` (Ubuntu 24.04+, Debian 12+) | `sudo apt install ./sheetsmith_*_amd64.deb` |
| `sheetsmith-linux-x86_64.flatpak` (any distribution) | `flatpak install --user ./sheetsmith-linux-x86_64.flatpak`, then `flatpak run io.github.mr0xb.Sheetsmith` |

The `.rpm` and `.deb` pull in WebKitGTK 4.1 and GTK 3. They aren't signed:
`dnf` installs them with a "skipped OpenPGP checks" warning, but plain
`rpm -i` on rpm 6 (Fedora 45) refuses unsigned packages unless given
`--nosignature`, and zypper needs `--allow-unsigned-rpm`. To update,
install the next release's package the same way. The bare binary needs
`webkit2gtk4.1` (Fedora) or `libwebkit2gtk-4.1-0` (Debian/Ubuntu)
installed.

The Flatpak downloads the GNOME 51 runtime from Flathub on first install.
It isn't on Flathub itself (its build downloads Go and npm packages, which
Flathub doesn't allow), and it has some limits:

- **Runtime.** Wails v2 needs WebKitGTK 4.1, which the GNOME runtime
  drops after GNOME 51 (supported until September 2027). Later bundles
  will need a bundled WebKitGTK or a port to WebKitGTK 6.0.
- **Printing.** Direct printing uses `lp`/`lpstat` built into the bundle,
  talking to your system's CUPS through the CUPS socket. Only printers that
  are set up as CUPS queues are listed: a network printer your desktop
  merely discovers (driverless/IPP Everywhere) has to be added in your
  printer settings first. *Open in PDF Viewer* goes through the desktop's
  open-file portal.
- **Files.** The app can read and write your home directory
  (`--filesystem=home`): projects refer to their images by path, exports
  write one file per page, and the Open/Save dialogs run inside the
  sandbox (Wails uses GTK's own file chooser, not the file chooser portal).
  Files elsewhere, such as `/media` or `/mnt`, can be dragged in, or opened
  after `flatpak override --user --filesystem=/media io.github.mr0xb.Sheetsmith`.
- **Network** is allowed, for *File › Import from Web Address* and pasted image links.

### Versioning

The version lives in `VERSION`. `make dev`/`make build` stamp it into the
binary along with a build number (the git commit count, or a UTC timestamp
outside a git checkout), the commit and the build date. All of it appears in
**Help › About**, which also links to
[github.com/mr0xb/sheetsmith](https://github.com/mr0xb/sheetsmith). The app
icon is `build/appicon.png`, rendered from `build/logo.svg`.

Releases are automatic. Every push to `main` that passes the tests publishes
a GitHub release tagged `v<VERSION>` with Linux (binary, `.rpm`, `.deb`,
Flatpak), Windows and macOS builds. If
that tag already exists, CI first bumps `VERSION` (and `productVersion` in
`wails.json`, used for the Windows/macOS bundles) and commits the bump to
`main`. The patch number goes up by default. Put `#minor` or `#major` in the
commit message or PR title to bump those instead. To pick a version by hand,
edit `VERSION` before merging: an untagged version is released as-is.

**Help › Check for Updates…** (or *Check for Updates* in About) asks
GitHub's releases API for the latest release and says whether you're up to
date, or shows the new version's release notes with a button to its
release page. Sheetsmith never checks on its own: there is no check at
startup or in the background, and the request carries no user data (just a
`Sheetsmith/<version>` User-Agent). Development builds (`0.1.0-dev`) count
as older than the release they lead up to. Set `SHEETSMITH_UPDATE_URL` to
test against another server that serves the same JSON.

## Features

- **Formats**: JPEG (auto-rotated from EXIF), PNG, WebP, BMP, TIFF, GIF,
  HEIC/HEIF (iPhone), AVIF, Photoshop PSD/PSB (flattened image), PDF,
  Adobe Illustrator `.ai`, and SVG/SVGZ. Mislabeled files (a JPEG named
  `.heic`) are detected by content.
- **Importing**: file dialog, drag & drop (onto a specific cell), **paste**
  (Ctrl+V an image or an image link), and **File › Import from Web Address**.
  New stickers (and duplicates and text) go on the page you're working on: the
  one in the middle of the view, or the last one you clicked (its label is
  bold); other pages are used only when it's full. Auto-pack still places
  stickers wherever they save the most paper.
  Pasted/downloaded images are saved under `~/.config/sheetsmith/imports`. PDF/AI render through PDFium compiled
  to WebAssembly; SVG through a pure-Go rasterizer. Vector files are
  rasterized at print resolution, no system libraries are needed, and
  transparency is kept. If a file is only partly supported (e.g. SVG text,
  extra PDF pages), it still imports and the UI shows a warning explaining what
  was skipped.
- **Pages**: US Letter/Legal/Tabold, A3–A6, B5, photo sizes, Super B, custom;
  portrait/landscape; as many sheets as you need (new pages are added when one fills up).
- **Layouts**:
  - *Grid*: rows × columns or fixed sticker size, optional brick offset.
  - *Honeycomb*: circles or hexagons (pointy or flat top).
  - *Label sheet template*: Avery 5160/8160, 5163/8163, 5164/8164, 5167/8167,
    L7160, L7163. Picking one sets the paper size. *Custom measurements* lets
    you enter any sheet's numbers (from Word's Label Options › Details) and save
    it as your own template.
  - *Auto-pack*: every sticker keeps its own size and aspect ratio and is packed
    to save paper, spilling onto new pages. *Allow rotation* lets it turn
    stickers 90° when that saves a page, or when a sticker only fits turned.
    The artwork, cut line and die-cut outline turn together (on the canvas
    and in every export), and the Placement panel keeps showing the sticker's
    own size and settings, applied before the turn.
  - *Free placement*: drag stickers anywhere and resize them with the corner handle.
  - Cell shapes: rectangle, rounded, circle/ellipse, hexagon. **Bleed** for every layout.
- **Text stickers**: captions, name and address labels. **Sticker › Add Text**
  (T, or the T button in the tool strip) puts one in the next empty cell;
  double-click it to edit. The *Text* panel sets the text (several lines),
  font (the bundled Go fonts plus every font installed on the computer),
  bold/italic, color, alignment (horizontal and vertical), line spacing,
  padding and an outline. *Size* is fixed, *Shrink to fit* (keeps the size
  unless the text is too long for the cell) or *Fill cell*; long lines wrap.
  Text is drawn from the font outlines at the output resolution, so it's as
  sharp as the printer allows, and background, border, rotation and die-cut
  outlines work as for images. A project that uses a font the computer
  doesn't have shows a warning and prints with Go instead; characters a
  font lacks come from fallback fonts.
- **Mail merge** (File › Mail Merge from CSV…, Ctrl+Shift+M): one label per
  row of a CSV/TSV file, e.g. addresses on Avery 5160, name badges or price
  labels. Write the label text with `{{Column}}` placeholders (or select a
  text sticker that has them; without one, a template with a line per column
  is made). The dialog detects the delimiter and header row, previews the
  first rows and labels, and warns about placeholders that match no column.
  *Start at label N* continues a partly used sheet, *copies per row* repeats
  each label, an optional *image column* gives each label its own picture
  (paths relative to the data file), and lines left empty (a blank
  "Address 2") are removed. Pages are added as needed. UTF-8 (with or
  without BOM), UTF-16 and Windows-1252 files, quoted fields with commas
  and line breaks, and Excel's `sep=` line are understood.
  The labels are ordinary stickers youcan still edit. The template moves off
  the sheet and remembers the data file, so after changing the template or
  the data, *Update labels* in its Text panel regenerates them.
- **Per-sticker editing**: placement (fit, zoom, pan, rotation, flip, background,
  border on/off with color and width, following the cell shape)
- **Die-cut outlines**: a backing in any color that follows the artwork's shape
  at a set width, with smoothing to bridge gaps and round inside corners.
  The cut line is traced as vectors from the artwork (after Remove Background
  and other adjustments), shown dashed on the canvas, and exported for
  cutting machines.
- **Effects**: Black & White, Colorize/Duotone, Invert, Posterize,
  Threshold/Stencil, Vignette, Film Grain, Halftone/Pop Art, Pixelate,
  Color Control (Hue/Sat, etc), light adjustments, etc.
- **Print resolution check**: each sticker's effective resolution (pixels of
  the original image per printed inch, after fit, zoom, cropping and the
  die-cut inset) is shown in its Placement panel. Stickers below 150 DPI get
  a badge in the Stickers list (red below 100 DPI), and Export and Print
  warn before output ("2 stickers will print below 150 DPI"). SVG, PDF and
  AI files are vector artwork and are never flagged.
- **Presets**: built-in looks (Pop, Vintage, Comic Dots, Stencil…), and you can
  save your own stacks and apply them to many stickers at once.
- **Editing**: drag stickers between cells to swap, duplicate or fill the sheet,
  copy settings to a selection, undo/redo (slider drags merge into one step),
  right-click menus, keyboard shortcuts, zoom and pan.
- **Output**: PDF (all pages in one file, vector cut lines including die-cut
  contours, JPEG or lossless images, embedded sRGB profile), PNG, JPEG (one
  file perpage at 150/300/600 DPI (recorded in the file, so other apps
  open it at its true printed size), plus cut files: **SVG** (cut lines
  only, or artwork + cut lines, at true physical size, for Cricut, Silhouette
  and Inkscape) and **DXF** (mm or inches, for vinyl/laser cutters and CAD). Options for:
  - *Silhouette print & cut* registration marks (Type 1), with a warning if
    stickers sit too close to them.
  - **Cricut Print Then Cut** (its own format, also File › Export for
    Cricut… and a button in the Print dialog). A Cricut only cuts sheets
    that Cricut Design Space prints itself, with its own marks, so Sheetsmith
    can't print for one; it saves a PNG per page for Design Space to print
    and cut instead. Design Space cuts along the edge of an uploaded image's
    opaque pixels, so each sticker is made opaque exactly inside its cut line
    (its die-cut outline or cell shape), with any transparent parts inside
    filled with the paper color: one clean cut per sticker, none around
    letters or holes. Sheetsmith's bleed is left out (Design Space's *Add
    Bleed* does it), and the image is cropped to the stickers. After
    exporting, the dialog lists the steps in Design Space, including the
    exact size to set, since Design Space doesn't always read the image's
    resolution. It warns when the stickers exceed Design Space's Print Then
    Cut area for the paper (current or older limits) or sit closer than 1/16
    in to each other, and the canvas outlines the area while this format is
    chosen.
  - *Crop marks* for a paper trimmer.
  - A printer *alignment offset* to correct off-center printing.
- **Printing**: File › Print (Ctrl+P) sends the sheet straight to a printer
  through CUPS (Linux, macOS), always at 100% scale and on paper matching
  the page size, with the same options as the PDF export (kept separately).
  *Open in PDF Viewer* is the fallback, and the only option on Windows for
  now: choose *Actual size / 100%* in the viewer's print dialog.
  - Each printer remembers its own print options, so switching printers in
    the dialog switches its options and alignment offsets too. A printer
    you haven't changed starts from the defaults (on upgrade, your previous
    print options).
  - *Printer alignment*: **Print Test Page** (also File › Print Alignment
    Test Page…) prints a page on the sheet's paper size with crosses 1 in
    (½ in on small paper) from each edge, a center cross, 100 mm and 4 in
    scale-check rulers, and two fold scales. Fold the page in half, edge
    to edge: the crease is the paper's center, and where it crosses each scale
    reads how far, and which way, the print is off (in mm or 1/32 in). Enter
    that under **Enter Measurements** and the printer's Shift right / Shift
    down are corrected and saved. The test page is printed with the current
    offsets, so printing it again checks the correction (the creases should
    land on 0). Calibrate in the orientation you print in: offsets apply in
    page coordinates.
- **Autosave**: 30 seconds after your last change (at most 2 minutes while
  you keep editing), a sheet with unsaved changes, including one never saved,
  is copied to `autosave/` in the config folder. If Sheetsmith crashes or is
  killed, the next start offers to *Restore* it (as anunsaved sheet with its
  original file name) or *Discard* it. Project saves are atomic: the file is written in
  full to a temporary file and then swapped in, so a crash mid-save never
  leaves a half-written project.
- **Projects** save as `.sheetsmith` JSON files that reference the original images.
  Each image's path is also stored relative to the project, so a folder holding
  the project and its images can be moved or renamed as a whole.
  - *File › Save as Bundle…* writes a self-contained `.sheetsmith` file (a zip
    with the project and a copy of every image, each stored once), to archive a
    project or send it to someone. It opens without the original images, and
    later saves keep it a bundle (the title bar shows a *bundle* tag). Open
    tells the two kinds apart by content, so both use thesame extension.
  - *File › Relink Missing Images…* lists images that are no longer where the
    project expects. Locate one and any others with the same names in that
    folder are relinked too (one undo step). Opening a project with missing
    images offersin a notification.

## Architecture

```
main.go / app.go         Wails window + thin bound API (dialogs, events)
app_mcp*.go              MCP server settings and its tools (call the editor like the UI does)
browserdev.go            same API over HTTP for browser development
internal/
  params/                schema system: controls described as []Spec, values as map
  registry/              generic plugin registry
  formats/               decoders (raster, exif, pdf, svg, modern = HEIC/AVIF, psd)
  importer/              paste & web-address imports
  adjust/                adjustments, one file each, plus helpers
  layout/                page sizes and layouts (grid, honeycomb, templates, pack/free)
  render/                sticker -> cell pixels (transform, adjustments, shape mask),
                         die-cut outlines (diecut.go), contour tracing (contour.go)
                         and text layers drawn from font outlines (text.go)
  merge/                 mail merge: CSV/TSV reading, {{placeholder}} filling
  fonts/                 font discovery: bundled Go fonts + system font folders,
                         family/style lookup with fallbacks
  export/                exporters (pdf, raster, svg, dxf), cut geometry (geom.go),
                         marks; pdfdoc/ minimal PDF writer + sRGB ICC profile;
                         density/ DPI metadata for PNG (pHYs) and JPEG (JFIF)
  document/              saved project model
  editor/                app core: state, undo history, pages, sources, previews, export
  presets/               saved adjustment stacks
  userdata/              per-user JSON storage (~/.config/sheetsmith): settings, presets, templates
  mcp/                   minimal MCP server: JSON-RPC over Streamable HTTP, tools only, token + localhost checks
  themes/                color themes: built-in JSON (embedded) written to the themes folder, loaded and checked
  printing/              direct printing through CUPS (lpstat, lp)
  applog/                in-memory backend log for the Debug Console (also echoed to stderr)
  updates/               manual update check: GitHub latest release, semver comparison
third_party/oksvg/       vendored SVG renderer with a gradient fix (see PATCHES.md)
frontend/src/
  lib/state.svelte.ts    global state; mirrors the Go editor's View
  lib/commands.ts        command registry: menus, shortcuts, context menus
  lib/panels.ts          dock panel registry
  lib/settingsTree.ts    Settings window page tree (pages in components/settings/)
  lib/themes.svelte.ts   loads the themes and installs them as [data-theme] CSS blocks
  lib/debuglog.svelte.ts Debug Console log: UI console, API call traces, backend log
  lib/controls/          Spec kind -> control component (ParamForm renders any []Spec)
  components/            title bar, toolbar, canvas, dock, dialogs
```

**Debug Console.** View › Debug Console (Ctrl+J, or the bug icon in the
status bar) docks a log under the canvas. It shows frontend `console` output
and uncetched errors (*UI*), every backend call with its duration (*API*),
the backend's own log (Go: imports, exports, printing, settings) and
Wails' messages (*Wails*), with level/source filters and search. It is closed
by default; the bug icon shows a red count when errors arrive while it's
closed. In Go, log with `applog.Infof` / `Warnf` / `Errorf` / `Debugf` (the
standard `log` package is routed there too). The backend keeps the last
1000 entries, so opening the console shows what happened before.

**One rendering path.** Previews and exports both call `render.RenderCell`.
The UI loads previews from `/preview/{id}?s=scale&k=key`, rendered by Go.
The key is a hash of everything that affects the pixels, so previews cache
well, and what you see is what prints. Originals are never modified. Each
source is kept as a ≤2400 px working copy, and exports reload the original
file whenever a sticker needs more resolution than that.

**Schema-driven UI.** Adjustments, layouts, exporters and sticker placement
describe their controls in Go (`params.Slider`, `params.Length`,
`params.Select`, …, with `.WithGroup()`, `.ShownWhen()`). The frontend's
`ParamForm` builds the controls from those specs, so most features need no
frontend code.

## Extending

| Add… | Do this |
|---|---|
| **Image format** | New file in `internal/formats/` with `func init() { RegisterRaster(order, "id", "Name", []string{"ext"}, decodeFunc) }`, or implement `Decoder` for anything complex (see `pdf.go`, `svg.go`). Return the image plus a `*formats.Warning` for partial imports. File dialogs and the drop filter pick it up automatically. |
| **Adjustment** | New file in `internal/adjust/`. Use `ChannelCurve` (same curve on R/G/B), `RGBCurves`, `PerPixel`, or `New` for spatial filters; see `brightness_contrast.go`. Its sliders appear in the *Add* menu automatically. |
| **Placement control** | Add a spec to `render.TransformSpecs()` and read it in `render.RenderCell`/`placement`. |
| **Layout** | Implement `layout.Layout` (one page of cells) in `internal/layout/` and `Register` it. Optional: `PageSuggester` to choose the paper (see `templates.go`), or `ItemLayout` for layouts where each sticker has its own size (see `pack.go`). Bleed and multi-page support come for free. A cell with `Rotated` set is drawn turned 90° clockwise by the renderer and every exporter; use `Cell.Upright()` for anything measured in the sticker's own frame. |
| **Label template** | Add an entry to `builtinTemplates` in `layout/templates.go` (the test checks it fits and is centered), or save one from theapp. |
| **Paper size** | `layout.RegisterPage(order, layout.PageSize{...})`. |
| **Export format** | Implement `export.Exporter` and `Register` it; see `raster.go`. Marks and alignment offset options are added automatically (`export.Marks` draws them). |
| **Built-in preset** | Add to `builtins()` in `internal/presets/presets.go`. |
| **Control kind** (existing: slider, number, length, toggle, select, color, curve, file) | Add a `Kind` in `params.go` + `types.ts`, write a component taking `ControlProps`, add it to `lib/controls/registry.ts`. |
| **Menu item / shortcut** | `registerCommands({...})` in `lib/commands.ts`, then reference its ID in `menus`. |
| **Dock panel** | Write a component using `<Panel>`, add it to `lib/panels.ts`. |
| **Settings page** | Write a component in `components/settings/`, add a leaf to `SETTINGS_TREE` in `lib/settingsTree.ts` (under an existing group or a new one) with a description and search keywords. |
| **Theme** | Users: drop a `<id>.json` into the themes folder (Settings › Appearance › Open Folder) and press Reload. Built-in: add the file to `internal/themes/defaults/` and its id to `BuiltinOrder`. A new color token goes in `themes.Tokens` and every built-in file. |

Example: a complete "Sepia" adjustment.

```go
package adjust

import "sheetsmith/internal/params"

func init() {
	Register(240, PerPixel(Info{
		ID: "sepia", Name: "Sepia", Category: "Effects",
		Params: []params.Spec{params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%")},
	}, func(v params.Values) PixelFunc {
		a := v.Float("amount", 100) / 100
		return func(r, g, b float64) (float64, float64, float64) {
			sr, sg, sb := .393*r+.769*g+.189*b, .349*r+.686*g+.168*b, .272*r+.534*g+.131*b
			return r + (sr-r)*a, g + (sg-g)*a, b + (sb-b)*a
		}
	}))
}
```

## Notes and limits

- Label templates match the published specs and are checked to be centered on
  their sheets, but printers vary: print a test page on plain paper, hold it
  against a label sheet, and use the *Printer alignment* offsets (in Print and
  in the PDF export) if needed.
- Silhouette marks use Studio's defaults (5 mm square, 20 mm × 0.5 mm L-marks,
  10 mm inset). Match the inset to Studio's Registration Marks panel.
- `.ai` files need Illustrator's default *Create PDF Compatible File* option.
  Very old PostScript-only `.ai` files are rejected with a message saying so.
- Color is processed in 8-bit sRGB. ICC profile handling (e.g. CMYK JPEGs,
  printer profiles) would be a natural next step, for example a libvips decoder plugin.
- HEIC/AVIF decode with WebAssembly builds of libavif/dav1d and a Rust HEIC
  decoder (all MIT/BSD). If libavif or libheif is installed system-wide it's
  used instead (faster).
- PSD import reads the flattened composite, which Photoshop saves when
  *Maximize Compatibility* is on (the default). ZIP-compressed composites
  aren't supported.
- CMYK output and printer-profile soft-proofing need a full color engine
  (LittleCMS). PDFs are tagged sRGB so print shops can convert accurately.
- SVG support covers shapes, paths, gradients, transforms, `<use>` and CSS
  classes (what Illustrator/Inkscape/Figma export for logos and stickers).
  Text, clip paths, masks, filters, patterns and embedded images aren't drawn.
  The sticker gets a warning, so convert text to outlines before exporting. If
  full SVG fidelity becomes important, a resvg-based decoder (Rust, via WASM or
  cgo) could replace `svg.go` without touching anything else.