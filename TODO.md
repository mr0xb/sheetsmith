# Sheetsmith: status & TODO

_Last updated: 2026-11-28 · version 0.1.0_

See `README.md` for features, architecture and how to extend each part.

## Where we are

Done and tested (Go unit tests in 8 packages, frontend type check, and
browser walkthroughs; the UI was also checked in WebKitGTK):

- **App shell**: Wails v2 + Svelte 5, frameless window with a custom title
  bar, Settings window (Ctrl+,) with themes loaded from JSON files in
  `~/.config/sheetsmith/themes` (Dark, Light, Nord, Dracula, Challenger Deep
  built in, plus System and user themes), units and panel reset, resizable dock with an elastic split
  between the panels and the Stickers list, command registry with menus and
  shortcuts, About window (logo, version, build, GitHub link, credits),
  Debug Console docked at the bottom (Ctrl+J; UI, API and Go logs).
- **Formats**: JPEG (EXIF rotation), PNG, WebP, BMP, TIFF, GIF, HEIC/HEIF,
  AVIF, PSD/PSB (flattened image), PDF, Illustrator `.ai`, SVG/SVGZ. Mislabeled
  files are detected by content. Partial imports (SVG text, multi-page PDFs)
  show a warning.
- **Importing**: file dialog, drag & drop onto cells, paste an image or a
  link (Ctrl+V), import from a web address.
- **Layouts**: grid (with brick offset), honeycomb (circles / hexagons),
  label templates (Avery 5160/5163/5164/5167, L7160/L7163, custom + saved),
  auto-pack (mixed sizes), free placement. Multiple pages, bleed, and
  rect / rounded / ellipse / hexagon cells.
- **Per-sticker**: placement (fit, zoom, pan, rotate, flip), background
  fill, border, **die-cut outline** (with a traced cut line shown on the
  canvas), and a non-destructive stack of 28 adjustments (including Remove
  Background, Curves, LUTs and Halftone). Presets (built-in and user).
- **Export**: PDF (multi-page, vector cut lines including die-cut contours,
  sRGB ICC tagged), PNG / JPEG (a file per page), SVG cut file, DXF cut
  file. Silhouette Type 1 registration marks, crop marks, printer alignment
  offset.
- **Printing**: Print dialog (Ctrl+P) that prints directly through CUPS
  (`lpstat`/`lp`) at 100% scale on matching paper, with Open in PDF Viewer
  as the fallback (the only option on Windows).
- **Projects**: `.sheetsmith` JSON with undo/redo. User data (settings,
  presets, saved templates, pasted/downloaded images) lives in
  `~/.config/sheetsmith`.

## Added on 2026-11-28

Built on one branch each and merged into `main`; the desktop-window and
real-world checks they still need are listed under Next up.

- [x] **Low-resolution warning** (`mr0xb/low-res-warning`): effective DPI per
      sticker, badge below 150 DPI, summary in Export/Print
- [x] **Printer calibration page + per-printer settings**
      (`mr0xb/printer-calibration`): alignment test page with rulers and a
      scale check; alignment offsets (and print options) saved per printer
- [x] **Text stickers** (`mr0xb/text-stickers`): captions/name labels with
      font, size/auto-fit, style, color, alignment, outline
- [x] **Mail merge for labels** (`mr0xb/mail-merge`, on top of text
      stickers): one label per CSV row, `{{Column}}` placeholders, start at
      cell N for partly used sheets
- [x] **Self-contained projects + relink** (`mr0xb/project-bundles`): save
      with the images inside, relative-path fallback, relink missing images
- [x] **Manual update check** (`mr0xb/update-check`): Help › Check for
      Updates and a button in About; no automatic network calls
- [x] **Linux packages** (`mr0xb/linux-packages`): .rpm, .deb and Flatpak
      built by CI and attached to each release, with .desktop/metainfo/icons
- [x] **Recent files** (`mr0xb/recent-files`): File › Open Recent
- [x] **DPI metadata in PNG/JPEG exports** (`mr0xb/export-dpi-metadata`):
      pHYs / JFIF density
- [x] **Cricut print-then-cut area warning** (`mr0xb/cricut-area-warning`)
- [x] **Auto-pack 90° rotation** (`mr0xb/pack-rotation`)
- [x] **Autosave and crash recovery** (`mr0xb/autosave-recovery`)

## Added on 2026-11-29

- [x] **Themes from JSON files** (`mr0xb/json-themes`): `~/.config/sheetsmith/themes/<id>.json`,
      built-ins written when missing, partial user themes, Open Folder / Reload in Settings
- [x] **Local MCP server** (`mr0xb/mcp-server`, on top of json-themes): opt-in in Settings,
      127.0.0.1 + bearer token, 27 tools for reading, editing, saving and exporting the open sheet;
      the window refreshes live. Still to try with a real client (Claude Code / Desktop) and in the
      native window (copy buttons use `navigator.clipboard` in WebKitGTK)
- [x] **IntelliJ-style Settings window** (`mr0xb/settings-tree`, on top of mcp-server): searchable
      page tree (keyboard: arrows, Home/End, type to search), breadcrumb, group pages with links,
      last page and collapsed groups remembered
- [x] **Cricut Print Then Cut export** (`mr0xb/cricut-print-then-cut`, on top of settings-tree):
      its own format (PNG per page masked to each sticker's cut line, cropped, no bleed),
      Design Space steps with the exact size, gap/area warnings, File › Export for Cricut…
      and a pointer in the Print dialog; the Cricut "marks" option on PNG/JPEG/SVG is gone
- [x] **MCP server on the network** (`mr0xb/mcp-network-listen`, on top of cricut-print-then-cut):
      Settings › MCP Server › Listen on (127.0.0.1, 0.0.0.0, ::, or one of this computer's IPs);
      network mode accepts IP/host-name Host headers, lists the URLs other machines use, warns
      about plain HTTP. Still to try from a second machine and through firewalld
- [x] **New stickers on the current page** (`mr0xb/paste-on-current-page`): paste, import,
      duplicate and Add Text go on the page in the middle of the view (or last clicked), right
      after the selected sticker when it's there; Free placement finds free space on that page

## Next up

- [x] **Put the project in git** and make the first commit. Build numbers
      then come from the commit count, and About shows the commit hash.
- [x] **Confirm the first CI release** (`.github/workflows/ci-cd.yml`). Every
      push and PR runs `make test`, `go vet` and `svelte-check`; pushes to
      `main` also build natively on Linux, Windows and macOS (universal `.app`,
      zipped) and publish one GitHub release tagged `v<VERSION>`, bumping
      `VERSION` first if that tag exists (see README › Versioning). Not yet
      run end-to-end:
  - [x] Commit `build/` (minus `build/bin`): `assets.go` embeds
        `build/appicon.png`, so CI's `go vet` fails without it
  - [x] Merge to `main` (PR #3)
  - [x] Check the run for that merge passed and the release has all three
        binaries (v0.1.0 and v0.2.0 were published by CI; the old
        `v9e93af5` release from before versioning can be deleted)
- [ ] **Test the native desktop app** (`make dev`). These parts only exist in
      the real window and haven't been exercised:
  - [ ] Moving the frameless window by its title bar, resizing it from the
        edges, double-click to maximize, and the min / max / close buttons
  - [ ] Native dialogs: Open, Save / Save As, Import, Export, and the LUT file picker
  - [ ] Dragging files from the desktop onto a cell (`OnFileDrop`), plus the
        drop-target highlight
  - [ ] Pasting images copied from another app (WebKitGTK clipboard data)
  - [ ] "Quit without saving?" prompt (Linux shows Yes/No; check the logic)
  - [ ] Print… straight to a real printer: check 100% scale, paper size
        selection (try Letter and A4) and copies; Open in PDF Viewer
        (`xdg-open`); Help › GitHub (opens the browser)
  - [ ] HiDPI / fractional scaling sharpness of previews
  - [ ] The 2026-11-28 features in the real window: Save as Bundle and
        Relink's Locate… (native dialogs), the mail merge Browse button, the
        unsaved-changes Save… choice, autosave cleanup on a normal quit, font
        rendering in text stickers, menus with submenus (Open Recent), and the
        low-res badges / Cricut outline / alignment panel in WebKitGTK
- [ ] **Verify printed output on paper**: label templates against real
      sheets, Silhouette marks against Silhouette Studio's Registration Marks
      settings (5 mm square, 20 mm × 0.5 mm L-marks, 10 mm inset are assumed),
      and a die-cut SVG/DXF in Cricut Design Space and Silhouette Studio.
- [ ] **Verify the 2026-11-28 features in the real world**: print the
      alignment test page on each printer and check that the corrected offsets
      center a sheet; send a Cricut Print Then Cut export through Design Space
      on a real machine: does the upload come in at the reported size, does
      the traced cut follow the die-cut outlines (and the 1/16 in gap
      warning match what the blade can do), and are the area limits right?;
      merge a real address CSV onto Avery 5160 sheets; install the .rpm/.deb
      and the Flatpak from the first CI release and try printing and file
      dialogs inside the Flatpak

## Backlog

### Printing & color
- [ ] Round/square sticker-sheet templates (e.g. Avery 22807): only add
      with measurements verified from the manufacturer's template files

### Editing
- [ ] Eyedropper for Remove Background / color controls (WebKitGTK's color
      input has no picker)
- [ ] Free placement: snapping, alignment/distribute, rotation handle
- [ ] Die-cut: option to keep interior holes (currently always filled)

### Projects & files
- [ ] Clean up unused pasted/downloaded images in `~/.config/sheetsmith/imports`

### Formats
- [ ] Full-fidelity SVG (text, masks, filters) via resvg, replacing
      `internal/formats/svg.go` (the current renderer is oksvg, vendored with
      a gradient patch)
- [ ] PSD with ZIP-compressed composite
- [ ] EPS: skipped on purpose (needs Ghostscript, AGPL)

### Quality & engineering
- [ ] 16-bit / float pipeline between adjustments (currently 8-bit per step)
- [ ] Tune Shadows/Highlights and Selective Color against Photoshop references
- [ ] Performance with many large stickers (preview rendering, contour
      tracing at 4 px/pt, full-resolution reloads at export)
- [ ] Commit the browser smoke tests (Playwright scripts against
      `make browserdev`) and the WebKitGTK offscreen screenshot script, then
      run them in the CI workflow
- [ ] Windows and macOS builds: CI produces them, but they haven't been
      launched yet (macOS frameless window loses the traffic-light buttons,
      so the custom ones are used everywhere)
- [ ] Linux arm64 build: add a `ubuntu-24.04-arm` row to the CI build matrix
      (it must build on an arm64 runner; CGO + GTK can't be cross-compiled
      from amd64 with plain `GOARCH`)
- [ ] Keyboard navigation and accessibility for the canvas

### Later (bigger features, after everything above)
- [ ] Edit several selected stickers at once (today: copy-to-selected commands)
- [ ] Before/after compare (hold `\`), histogram panel, undo history panel
- [ ] Direct printing on Windows (no CUPS; would need the Win32 print
      spooler, or a bundled PDF renderer)
- [ ] CMYK export and printer-profile soft-proofing (needs LittleCMS via
      cgo + `lcms2-devel`; add as an optional plugin/build tag)
- [ ] QR codes and barcodes as a sticker kind (builds on text stickers and
      mail merge: one code per CSV row)

## Developer notes

- `make dev` runs the desktop app, `make build` makes a release binary,
  `make test` / `make check` run the checks, and `make browserdev` runs the
  real UI and backend in a normal browser (no native dialogs there).
- The Debug Console (Ctrl+J) shows the UI console, every backend call with
  its timing, and the Go log. Log from Go with `applog.Infof` and friends.
- WebKitGTK renders differently from Chromium (native `<select>` padding,
  for one). Check UI changes in both: the WebKitGTK offscreen snapshot uses a
  headless Weston (`weston --backend=headless`) plus a small Python/GI script
  that loads the browserdev URL in `WebKit2.WebView` and saves a snapshot.
- `third_party/oksvg` is vendored with a patch (see its `PATCHES.md`).
  Upstream `srwiley/oksvg` and `rasterx` got unexpected new commits on
  2026-11-28; don't switch to them without reviewing.
- `round_1.sheetsmith` in the repo root is a user project file, not part of the app.
- Source images load in the background, and a sticker's `PreviewKey` includes
  its load status. Editor tests that compare preview keys must call
  `waitAll(t, e)` first, or they flake on slow machines such as CI runners.
- CI builds Linux with `-tags webkit2_41`: Ubuntu 24.04 runners only ship
  WebKitGTK 4.1, the same as Fedora.
