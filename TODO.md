# Sheetsmith: status & TODO

_Last updated: 2026-11-28 · version 0.1.0_

See `README.md` for features, architecture and how to extend each part.

## Where we are

Done and tested (Go unit tests in 8 packages, frontend type check, and
browser walkthroughs; the UI was also checked in WebKitGTK):

- **App shell**: Wails v2 + Svelte 5, frameless window with a custom title
  bar, Settings window (Ctrl+,) with six themes (System, Dark, Light, Nord,
  Dracula, Challenger Deep), units and panel reset, resizable dock with an elastic split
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

## Next up

- [x] **Put the project in git** and make the first commit. Build numbers
      then come from the commit count, and About shows the commit hash.
- [ ] **Confirm the first CI release** (`.github/workflows/ci-cd.yml`). Every
      push and PR runs `make test`, `go vet` and `svelte-check`; pushes to
      `main` also build natively on Linux, Windows and macOS (universal `.app`,
      zipped) and publish one GitHub release tagged `v<VERSION>`, bumping
      `VERSION` first if that tag exists (see README › Versioning). Not yet
      run end-to-end:
  - [x] Commit `build/` (minus `build/bin`): `assets.go` embeds
        `build/appicon.png`, so CI's `go vet` fails without it
  - [x] Merge to `main` (PR #3)
  - [ ] Check the run for that merge passed and the release has all three binaries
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
- [ ] **Verify printed output on paper**: label templates against real
      sheets, Silhouette marks against Silhouette Studio's Registration Marks
      settings (5 mm square, 20 mm × 0.5 mm L-marks, 10 mm inset are assumed),
      and a die-cut SVG/DXF in Cricut Design Space and Silhouette Studio.

## Backlog

### Printing & color
- [ ] CMYK export and printer-profile soft-proofing (needs LittleCMS via
      cgo + `lcms2-devel`; add as an optional plugin/build tag)
- [ ] Cricut print-then-cut helper: warn when content exceeds the
      6.75 × 9.25 in print-then-cut area
- [ ] Write DPI metadata into PNG/JPEG exports (pHYs / JFIF density)
- [ ] Round/square sticker-sheet templates (e.g. Avery 22807): only add
      with measurements verified from the manufacturer's template files

### Editing
- [ ] Text stickers (captions/name labels: font, color, outline); this is a
      new non-image layer type
- [ ] Edit several selected stickers at once (today: copy-to-selected commands)
- [ ] Eyedropper for Remove Background / color controls (WebKitGTK's color
      input has no picker)
- [ ] Before/after compare (hold `\`), histogram panel, undo history panel
- [ ] Free placement: snapping, alignment/distribute, rotation handle
- [ ] Auto-pack: allow 90° rotation to fit more per page
- [ ] Die-cut: option to keep interior holes (currently always filled)

### Projects & files
- [ ] Relink missing images when a project's files have moved
- [ ] "Collect for output": save a project with copies of its images
- [ ] Clean up unused pasted/downloaded images in `~/.config/sheetsmith/imports`
- [ ] Recent files list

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
- [ ] Direct printing on Windows (no CUPS; would need the Win32 print
      spooler, or a bundled PDF renderer)
- [ ] Windows and macOS builds: CI produces them, but they haven't been
      launched yet (macOS frameless window loses the traffic-light buttons,
      so the custom ones are used everywhere)
- [ ] Linux arm64 build: add a `ubuntu-24.04-arm` row to the CI build matrix
      (it must build on an arm64 runner; CGO + GTK can't be cross-compiled
      from amd64 with plain `GOARCH`)
- [ ] Keyboard navigation and accessibility for the canvas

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
