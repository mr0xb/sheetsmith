package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/image/draw"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/applog"
	"sheetsmith/internal/document"
	"sheetsmith/internal/editor"
	"sheetsmith/internal/export"
	"sheetsmith/internal/fonts"
	"sheetsmith/internal/importer"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/mcp"
	"sheetsmith/internal/params"
	"sheetsmith/internal/presets"
	"sheetsmith/internal/render"
)

// The tools the MCP server offers. Each one calls the same editor methods
// as the UI and then tells the window to refresh ("document-changed"), so
// every change shows at once and is one step on the Undo stack.

const mcpInstructions = `Sheetsmith lays out images and text as stickers on printable sheets, and exports print-ready PDF/PNG/JPEG/SVG/DXF. These tools act on the sheet open in the user's Sheetsmith window: changes appear there at once and the user can undo them (Ctrl+Z).

Start with get_document (the sheet) and get_capabilities (layouts, page sizes, adjustments, exporters and their option keys). Lengths are in points (72 per inch, about 2.835 per mm). Cells and pages are numbered from 0. Option values not given keep their current or default value.

Check your work with render_page, which returns a picture of a page. Nothing is written to disk until save_project or export_sheet; both take absolute paths (all paths are on the computer running Sheetsmith, which may not be the one you run on; import_images also takes web addresses) and refuse to overwrite an existing file unless overwrite is true. open_project and new_document refuse to throw away unsaved changes unless discard is true; ask the user before passing it.`

// ---- JSON Schema helpers ----

type props = map[string]any

func object(p props, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": p, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func strList(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}
func values(desc string) map[string]any {
	return map[string]any{"type": "object", "description": desc, "additionalProperties": true}
}

// args decodes a tool's arguments, rejecting unknown keys so typos surface.
func args[T any](raw json.RawMessage) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("invalid arguments: %w", err)
	}
	return v, nil
}

// handler adapts a typed function to an mcp tool handler.
func handler[T any](fn func(ctx context.Context, a T) (*mcp.Result, error)) func(context.Context, json.RawMessage) (*mcp.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (*mcp.Result, error) {
		a, err := args[T](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, a)
	}
}

// ---- Results ----

// docBrief is the short state returned after each edit.
type docBrief struct {
	File     string   `json:"file,omitempty"`
	Dirty    bool     `json:"unsavedChanges"`
	Pages    int      `json:"pages"`
	Stickers int      `json:"stickers"`
	CanUndo  bool     `json:"canUndo"`
	CanRedo  bool     `json:"canRedo"`
	Added    []string `json:"added,omitempty"`
	Skipped  []string `json:"skipped,omitempty"`
	Note     string   `json:"note,omitempty"`
}

func brief(v editor.View) docBrief {
	return docBrief{File: v.FilePath, Dirty: v.Dirty, Pages: v.Pages, Stickers: len(v.Stickers), CanUndo: v.CanUndo, CanRedo: v.CanRedo}
}

// changed tells the window to reload the document and returns a brief.
func (a *App) changed(v editor.View, err error) (*mcp.Result, error) {
	a.emit("document-changed")
	if err != nil {
		return nil, err
	}
	return mcp.JSON(brief(v)), nil
}

func (a *App) sticker(id string) (editor.StickerView, error) {
	for _, s := range a.ed.State().Stickers {
		if s.ID == id {
			return s, nil
		}
	}
	return editor.StickerView{}, fmt.Errorf("no sticker with id %q (see get_document)", id)
}

func merged(base, over params.Values) params.Values {
	out := base.Clone()
	if out == nil {
		out = params.Values{}
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

// absPath expands ~ and requires an absolute path.
func absPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%q is not an absolute path", p)
	}
	return filepath.Clean(p), nil
}

func refuseOverwrite(paths []string) error {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s already exists; pass overwrite: true to replace it", p)
		}
	}
	return nil
}

func (a *App) refuseDirty(discard bool) error {
	if v := a.ed.State(); v.Dirty && !discard {
		return errors.New("the open sheet has unsaved changes; save it first, or ask the user and pass discard: true")
	}
	return nil
}

// ---- Tools ----

func (a *App) newMCPServer(token string) *mcp.Server {
	s := &mcp.Server{
		Name: "sheetsmith", Version: version, Token: token, Instructions: mcpInstructions,
		Log: func(f string, args ...any) { applog.Infof("mcp: "+f, args...) },
	}
	s.Add(a.mcpTools()...)
	return s
}

func (a *App) mcpTools() []mcp.Tool {
	type none struct{}
	type idArg struct {
		ID string `json:"id"`
	}
	return []mcp.Tool{
		// ---- Read ----
		{
			Name: "get_document", Title: "Get the open sheet", ReadOnly: true,
			Description: "The open sheet: file, page size, layout and its values, page count, and every sticker (id, name, image source or text, cell, transform, adjustments, load status, effective print DPI). Set include_cells for the cell rectangles.",
			InputSchema: object(props{"include_cells": boolean("Also list every cell's rectangle (points) and page.")}),
			Handler: handler(func(_ context.Context, in struct {
				IncludeCells bool `json:"include_cells"`
			}) (*mcp.Result, error) {
				v := a.ed.State()
				type sticker struct {
					editor.StickerView
					PreviewKey string `json:"previewKey,omitempty"` // hide
				}
				out := struct {
					editor.View
					Stickers []sticker     `json:"stickers"`
					Cells    []layout.Cell `json:"cells,omitempty"`
					Units    string        `json:"units"`
				}{View: v, Units: "points (1/72 in)"}
				for _, s := range v.Stickers {
					out.Stickers = append(out.Stickers, sticker{StickerView: s})
				}
				if in.IncludeCells {
					out.Cells = v.Cells
				}
				return mcp.JSON(out), nil
			}),
		},
		{
			Name: "get_capabilities", Title: "List options", ReadOnly: true,
			Description: "What can be set: layouts (with their option keys), page sizes, sticker transform options, text style options, adjustments, presets, exporters (with their options) and importable formats. Pass section to get only one part.",
			InputSchema: object(props{"section": map[string]any{
				"type": "string", "description": "Only this part.",
				"enum": []string{"layouts", "pages", "transform", "text", "adjustments", "presets", "exporters", "formats"},
			}}),
			Handler: handler(func(_ context.Context, in struct {
				Section string `json:"section"`
			}) (*mcp.Result, error) {
				c := a.Capabilities()
				all := map[string]any{
					"layouts": c.Layouts, "pages": c.Pages, "transform": c.Transform, "text": render.TextSpecs(),
					"adjustments": c.Adjustments, "presets": presets.List(), "exporters": c.Exporters, "formats": c.Formats,
				}
				if in.Section != "" {
					part, ok := all[in.Section]
					if !ok {
						return nil, fmt.Errorf("unknown section %q", in.Section)
					}
					return mcp.JSON(map[string]any{in.Section: part}), nil
				}
				return mcp.JSON(all), nil
			}),
		},
		{
			Name: "list_fonts", Title: "List fonts", ReadOnly: true,
			Description: "Font families available for text stickers.",
			InputSchema: object(props{"filter": str("Only families whose name contains this (case-insensitive).")}),
			Handler: handler(func(_ context.Context, in struct {
				Filter string `json:"filter"`
			}) (*mcp.Result, error) {
				var names []string
				for _, f := range fonts.Default().Families() {
					if in.Filter == "" || strings.Contains(strings.ToLower(f.Name), strings.ToLower(in.Filter)) {
						names = append(names, f.Name)
					}
				}
				return mcp.JSON(map[string]any{"default": fonts.DefaultFamily, "families": names}), nil
			}),
		},
		{
			Name: "render_page", Title: "Look at a page", ReadOnly: true,
			Description: "A PNG picture of one page as it will print (without cut lines or marks), to check the result.",
			InputSchema: object(props{
				"page":     integer("Page number, from 0. Default 0."),
				"max_size": integer("Longest side in pixels, 256 to 2048. Default 1024."),
			}),
			Handler: handler(func(ctx context.Context, in struct {
				Page    int `json:"page"`
				MaxSize int `json:"max_size"`
			}) (*mcp.Result, error) {
				return a.renderPage(ctx, in.Page, in.MaxSize)
			}),
		},

		// ---- Edit ----
		{
			Name: "import_images", Title: "Add images",
			Description: "Adds image files (absolute paths) and/or images downloaded from web addresses as stickers, filling empty cells from start_cell on (pages are added when the sheet is full).",
			InputSchema: object(props{
				"paths":      strList("Absolute paths of image files (JPEG, PNG, WebP, SVG, PDF, PSD, HEIC, ...)."),
				"urls":       strList("http(s) addresses of images to download."),
				"start_cell": integer("First cell to fill (from 0). Default: the first empty cell."),
			}),
			Handler: handler(func(ctx context.Context, in struct {
				Paths     []string `json:"paths"`
				URLs      []string `json:"urls"`
				StartCell *int     `json:"start_cell"`
			}) (*mcp.Result, error) {
				if len(in.Paths)+len(in.URLs) == 0 {
					return nil, errors.New("give paths or urls")
				}
				var files, skipped []string
				for _, p := range in.Paths {
					ap, err := absPath(p)
					if err != nil {
						skipped = append(skipped, err.Error())
						continue
					}
					files = append(files, ap)
				}
				for _, u := range in.URLs {
					p, err := importer.Download(ctx, u)
					if err != nil {
						skipped = append(skipped, fmt.Sprintf("%s: %v", u, err))
						continue
					}
					files = append(files, p)
				}
				start := -1
				if in.StartCell != nil {
					start = *in.StartCell
				}
				var res editor.ImportResult
				if len(files) > 0 {
					res = a.importFiles(files, start, -1)
				} else {
					res.View = a.ed.State()
				}
				a.emit("document-changed")
				b := brief(res.View)
				b.Added, b.Skipped = res.Added, append(skipped, res.Skipped...)
				r := mcp.JSON(b)
				r.IsError = len(b.Added) == 0
				return r, nil
			}),
		},
		{
			Name: "add_text", Title: "Add a text sticker",
			Description: "Adds a text sticker (a caption or label) in the first empty cell from start_cell on. Style keys are in get_capabilities section \"text\" (size, bold, color, align, ...).",
			InputSchema: object(props{
				"text":       str("The text; \\n starts a new line."),
				"font":       str("Font family (see list_fonts)."),
				"style":      values("Text style values, e.g. {\"sizing\":\"fit\",\"bold\":true,\"color\":\"#cc0000\"}."),
				"start_cell": integer("First cell to try (from 0). Default: the first empty cell."),
			}, "text"),
			Handler: handler(func(_ context.Context, in struct {
				Text      string        `json:"text"`
				Font      string        `json:"font"`
				Style     params.Values `json:"style"`
				StartCell *int          `json:"start_cell"`
			}) (*mcp.Result, error) {
				if err := checkKeys("text style", render.TextSpecs(), in.Style); err != nil {
					return nil, err
				}
				t := render.NewText(in.Text)
				if in.Font != "" {
					t.Font = in.Font
				}
				t.Style = merged(t.Style, in.Style)
				t.Normalize()
				start := -1
				if in.StartCell != nil {
					start = *in.StartCell
				}
				res := a.ed.AddText(start, t)
				a.emit("document-changed")
				if len(res.Added) == 0 {
					return nil, fmt.Errorf("not added: %s", strings.Join(res.Skipped, "; "))
				}
				b := brief(res.View)
				b.Added = res.Added
				return mcp.JSON(b), nil
			}),
		},
		{
			Name: "set_text", Title: "Change a text sticker",
			Description: "Changes a text sticker's text, font or style. Only the given fields change.",
			InputSchema: object(props{
				"id":    str("Sticker id."),
				"text":  str("New text."),
				"font":  str("Font family."),
				"style": values("Style values to change."),
			}, "id"),
			Handler: handler(func(_ context.Context, in struct {
				ID    string        `json:"id"`
				Text  *string       `json:"text"`
				Font  *string       `json:"font"`
				Style params.Values `json:"style"`
			}) (*mcp.Result, error) {
				s, err := a.sticker(in.ID)
				if err != nil {
					return nil, err
				}
				if s.Text == nil {
					return nil, errors.New("not a text sticker")
				}
				if err := checkKeys("text style", render.TextSpecs(), in.Style); err != nil {
					return nil, err
				}
				t := s.Text.Clone()
				if in.Text != nil {
					t.Text = *in.Text
				}
				if in.Font != nil {
					t.Font = *in.Font
				}
				t.Style = merged(t.Style, in.Style)
				return a.changed(a.ed.SetText(in.ID, *t, editor.Change{}))
			}),
		},
		{
			Name: "set_page", Title: "Set the paper",
			Description: "Changes the paper: size id (see get_capabilities section \"pages\"), orientation, custom size, background color. Only the given fields change.",
			InputSchema: object(props{
				"size_id":    str("Page size id, e.g. \"letter\", \"a4\", or \"custom\"."),
				"landscape":  boolean("Landscape orientation."),
				"custom_w":   num("Custom width in points (size_id \"custom\")."),
				"custom_h":   num("Custom height in points (size_id \"custom\")."),
				"background": str("Background color \"#rrggbb\"."),
			}),
			Handler: handler(func(_ context.Context, in struct {
				SizeID     *string  `json:"size_id"`
				Landscape  *bool    `json:"landscape"`
				CustomW    *float64 `json:"custom_w"`
				CustomH    *float64 `json:"custom_h"`
				Background *string  `json:"background"`
			}) (*mcp.Result, error) {
				p := a.ed.State().Page
				if in.SizeID != nil {
					p.SizeID = *in.SizeID
				}
				if in.Landscape != nil {
					p.Landscape = *in.Landscape
				}
				if in.CustomW != nil {
					p.CustomW = *in.CustomW
				}
				if in.CustomH != nil {
					p.CustomH = *in.CustomH
				}
				if in.Background != nil {
					p.Background = *in.Background
				}
				if p.SizeID != layout.CustomPageID && !validPageSize(p.SizeID) {
					return nil, fmt.Errorf("unknown page size %q (see get_capabilities section \"pages\")", p.SizeID)
				}
				return a.changed(a.ed.SetPage(p, editor.Change{}))
			}),
		},
		{
			Name: "set_layout", Title: "Set the layout",
			Description: "Chooses how stickers are arranged (grid, honeycomb, label templates, auto-pack, free placement) and its values (columns, margins, gaps, cell shape, bleed...). Keys are in get_capabilities section \"layouts\". With the same type, only the given values change; with a new type, values start from its defaults.",
			InputSchema: object(props{
				"type":   str("Layout id. Default: the current one."),
				"values": values("Layout values to set."),
			}),
			Handler: handler(func(_ context.Context, in struct {
				Type   string        `json:"type"`
				Values params.Values `json:"values"`
			}) (*mcp.Result, error) {
				cur := a.ed.State().Layout
				cfg := document.LayoutConfig{Type: cur.Type, Values: merged(cur.Values, in.Values)}
				if in.Type != "" && in.Type != cur.Type {
					cfg = document.LayoutConfig{Type: in.Type, Values: merged(nil, in.Values)}
				}
				l, ok := layout.Get(cfg.Type)
				if !ok {
					return nil, fmt.Errorf("unknown layout %q (see get_capabilities section \"layouts\")", cfg.Type)
				}
				if err := checkKeys(cfg.Type+" layout", layout.Specs(l), in.Values); err != nil {
					return nil, err
				}
				return a.changed(a.ed.SetLayout(cfg, editor.Change{}))
			}),
		},
		{
			Name: "set_transform", Title: "Place stickers",
			Description: "Changes how stickers sit in their cells: fit, zoom, pan, rotation, flips, background, border, die-cut outline... Keys are in get_capabilities section \"transform\". Only the given values change.",
			InputSchema: object(props{
				"ids":    strList("Sticker ids."),
				"values": values("Transform values to set."),
			}, "ids", "values"),
			Handler: handler(func(_ context.Context, in struct {
				IDs    []string      `json:"ids"`
				Values params.Values `json:"values"`
			}) (*mcp.Result, error) {
				if err := checkKeys("transform", render.TransformSpecs(), in.Values); err != nil {
					return nil, err
				}
				var v editor.View
				for _, id := range in.IDs {
					s, err := a.sticker(id)
					if err != nil {
						return a.changed(v, err)
					}
					if v, err = a.ed.SetTransform(id, merged(s.Transform, in.Values), editor.Change{}); err != nil {
						return a.changed(v, err)
					}
				}
				return a.changed(a.ed.State(), nil)
			}),
		},
		{
			Name: "set_adjustments", Title: "Adjust sticker images",
			Description: "Sets (or with append, adds to) the stack of image adjustments on stickers, e.g. [{\"type\":\"brightness-contrast\",\"values\":{...}}]. Types and their value keys are in get_capabilities section \"adjustments\". An empty list removes all adjustments.",
			InputSchema: object(props{
				"ids": strList("Sticker ids."),
				"adjustments": map[string]any{
					"type": "array", "description": "Adjustments, applied in order.",
					"items": object(props{
						"type":    str("Adjustment id."),
						"enabled": boolean("Default true."),
						"values":  values("Values to set; others keep their defaults."),
					}, "type"),
				},
				"append": boolean("Add after the existing adjustments instead of replacing them."),
			}, "ids", "adjustments"),
			Handler: handler(func(_ context.Context, in struct {
				IDs         []string `json:"ids"`
				Adjustments []struct {
					Type    string        `json:"type"`
					Enabled *bool         `json:"enabled"`
					Values  params.Values `json:"values"`
				} `json:"adjustments"`
				Append bool `json:"append"`
			}) (*mcp.Result, error) {
				stack := []adjust.Instance{}
				for _, x := range in.Adjustments {
					inst, err := adjust.NewInstance(x.Type)
					if err != nil {
						return nil, err
					}
					if ad, ok := adjust.Get(x.Type); ok {
						if err := checkKeys(x.Type, ad.Info().Params, x.Values); err != nil {
							return nil, err
						}
					}
					if x.Enabled != nil {
						inst.Enabled = *x.Enabled
					}
					inst.Values = merged(inst.Values, x.Values)
					stack = append(stack, inst)
				}
				for _, id := range in.IDs {
					if _, err := a.sticker(id); err != nil {
						return nil, err
					}
				}
				return a.changed(a.ed.ApplyAdjustments(in.IDs, adjust.Normalize(stack), in.Append))
			}),
		},
		{
			Name: "apply_preset", Title: "Apply a preset",
			Description: "Puts a saved adjustment preset (see get_capabilities section \"presets\") on stickers.",
			InputSchema: object(props{
				"ids":    strList("Sticker ids."),
				"name":   str("Preset name."),
				"append": boolean("Add after the existing adjustments instead of replacing them."),
			}, "ids", "name"),
			Handler: handler(func(_ context.Context, in struct {
				IDs    []string `json:"ids"`
				Name   string   `json:"name"`
				Append bool     `json:"append"`
			}) (*mcp.Result, error) {
				return a.changed(a.ApplyPreset(in.IDs, in.Name, in.Append))
			}),
		},
		{
			Name: "rename_sticker", Title: "Rename a sticker",
			Description: "Sets a sticker's display name.",
			InputSchema: object(props{"id": str("Sticker id."), "name": str("New name.")}, "id", "name"),
			Handler: handler(func(_ context.Context, in struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}) (*mcp.Result, error) {
				return a.changed(a.ed.Rename(in.ID, in.Name))
			}),
		},
		{
			Name: "move_sticker", Title: "Move a sticker to a cell",
			Description: "Moves a sticker to another cell (from 0), swapping with any sticker already there. -1 takes it off the sheet.",
			InputSchema: object(props{"id": str("Sticker id."), "cell": integer("Target cell.")}, "id", "cell"),
			Handler: handler(func(_ context.Context, in struct {
				ID   string `json:"id"`
				Cell int    `json:"cell"`
			}) (*mcp.Result, error) {
				return a.changed(a.ed.MoveSticker(in.ID, in.Cell))
			}),
		},
		{
			Name: "set_sticker_geometry", Title: "Size or position a sticker",
			Description: "For auto-pack and free placement layouts: a sticker's own size (w, h; 0 returns to the layout's size) and, in free placement, its position (x, y from the page's top-left, and page). Points.",
			InputSchema: object(props{
				"id": str("Sticker id."), "w": num("Width."), "h": num("Height."),
				"x": num("Left edge."), "y": num("Top edge."), "page": integer("Page, from 0."),
			}, "id"),
			Handler: handler(func(_ context.Context, in struct {
				ID   string   `json:"id"`
				W    *float64 `json:"w"`
				H    *float64 `json:"h"`
				X    *float64 `json:"x"`
				Y    *float64 `json:"y"`
				Page *int     `json:"page"`
			}) (*mcp.Result, error) {
				s, err := a.sticker(in.ID)
				if err != nil {
					return nil, err
				}
				var v editor.View
				if in.W != nil || in.H != nil {
					w, h := 0.0, 0.0
					if s.Size != nil {
						w, h = s.Size.W, s.Size.H
					}
					if in.W != nil {
						w = *in.W
					}
					if in.H != nil {
						h = *in.H
					}
					if v, err = a.ed.SetStickerSize(in.ID, w, h, editor.Change{}); err != nil {
						return a.changed(v, err)
					}
				}
				if in.X != nil || in.Y != nil || in.Page != nil {
					cur := a.ed.State()
					var x, y float64
					page := 0
					if s.Pos != nil {
						x, y, page = s.Pos.X, s.Pos.Y, s.Pos.Page
					} else if s.Cell >= 0 && s.Cell < len(cur.Cells) {
						c := cur.Cells[s.Cell]
						x, y, page = c.Rect.X, c.Rect.Y, c.Page
					}
					if in.X != nil {
						x = *in.X
					}
					if in.Y != nil {
						y = *in.Y
					}
					if in.Page != nil {
						page = *in.Page
					}
					if v, err = a.ed.SetStickerPos(in.ID, x, y, page, editor.Change{}); err != nil {
						return a.changed(v, err)
					}
				}
				return a.changed(a.ed.State(), nil)
			}),
		},
		{
			Name: "remove_stickers", Title: "Remove stickers", Destructive: true,
			Description: "Removes stickers from the sheet (undoable).",
			InputSchema: object(props{"ids": strList("Sticker ids.")}, "ids"),
			Handler: handler(func(_ context.Context, in struct {
				IDs []string `json:"ids"`
			}) (*mcp.Result, error) {
				return a.changed(a.ed.RemoveStickers(in.IDs))
			}),
		},
		{
			Name: "duplicate_sticker", Title: "Duplicate a sticker",
			Description: "Copies a sticker into the next empty cell on its page (another page only when that one is full), or with fill into every empty cell.",
			InputSchema: object(props{"id": str("Sticker id."), "fill": boolean("Fill every empty cell.")}, "id"),
			Handler: handler(func(_ context.Context, in struct {
				ID   string `json:"id"`
				Fill bool   `json:"fill"`
			}) (*mcp.Result, error) {
				return a.changed(a.ed.Duplicate(in.ID, in.Fill))
			}),
		},
		{
			Name: "copy_settings", Title: "Copy settings between stickers",
			Description: "Copies one sticker's placement (transform) and/or adjustments to others.",
			InputSchema: object(props{
				"from": str("Source sticker id."), "to": strList("Target sticker ids."),
				"transform": boolean("Copy placement."), "adjustments": boolean("Copy adjustments."),
			}, "from", "to"),
			Handler: handler(func(_ context.Context, in struct {
				From        string   `json:"from"`
				To          []string `json:"to"`
				Transform   bool     `json:"transform"`
				Adjustments bool     `json:"adjustments"`
			}) (*mcp.Result, error) {
				if !in.Transform && !in.Adjustments {
					return nil, errors.New("set transform and/or adjustments")
				}
				return a.changed(a.ed.CopySettings(in.From, in.To, in.Transform, in.Adjustments))
			}),
		},
		{
			Name: "auto_arrange", Title: "Arrange stickers",
			Description: "Packs the stickers into the first cells in order, closing gaps.",
			InputSchema: object(props{}),
			Handler: handler(func(context.Context, none) (*mcp.Result, error) {
				return a.changed(a.ed.AutoArrange())
			}),
		},
		{
			Name: "add_page", Title: "Add a page",
			Description: "Adds an empty page at the end.",
			InputSchema: object(props{}),
			Handler: handler(func(context.Context, none) (*mcp.Result, error) {
				return a.changed(a.ed.AddPage())
			}),
		},
		{
			Name: "remove_page", Title: "Remove a page", Destructive: true,
			Description: "Removes a page and the stickers on it (undoable). With empty_only, removes every empty page instead.",
			InputSchema: object(props{"page": integer("Page, from 0."), "empty_only": boolean("Remove all empty pages.")}),
			Handler: handler(func(_ context.Context, in struct {
				Page      *int `json:"page"`
				EmptyOnly bool `json:"empty_only"`
			}) (*mcp.Result, error) {
				if in.EmptyOnly {
					return a.changed(a.ed.RemoveEmptyPages())
				}
				if in.Page == nil {
					return nil, errors.New("give page, or empty_only")
				}
				return a.changed(a.ed.RemovePage(*in.Page))
			}),
		},
		{
			Name: "undo", Title: "Undo",
			Description: "Undoes the last change(s), whether made here or by the user.",
			InputSchema: object(props{"steps": integer("How many changes. Default 1.")}),
			Handler: handler(func(_ context.Context, in struct {
				Steps int `json:"steps"`
			}) (*mcp.Result, error) {
				v := a.ed.State()
				for range max(1, min(in.Steps, 200)) {
					v = a.ed.Undo()
				}
				return a.changed(v, nil)
			}),
		},
		{
			Name: "redo", Title: "Redo",
			Description: "Redoes undone change(s).",
			InputSchema: object(props{"steps": integer("How many changes. Default 1.")}),
			Handler: handler(func(_ context.Context, in struct {
				Steps int `json:"steps"`
			}) (*mcp.Result, error) {
				v := a.ed.State()
				for range max(1, min(in.Steps, 200)) {
					v = a.ed.Redo()
				}
				return a.changed(v, nil)
			}),
		},

		// ---- Files ----
		{
			Name: "new_document", Title: "Start a new sheet", Destructive: true,
			Description: "Replaces the open sheet with an empty one.",
			InputSchema: object(props{"discard": boolean("Throw away unsaved changes (ask the user first).")}),
			Handler: handler(func(_ context.Context, in struct {
				Discard bool `json:"discard"`
			}) (*mcp.Result, error) {
				if err := a.refuseDirty(in.Discard); err != nil {
					return nil, err
				}
				return a.changed(a.ed.NewDocument(), nil)
			}),
		},
		{
			Name: "open_project", Title: "Open a project", Destructive: true,
			Description: "Opens a .sheetsmith project (or bundle) in place of the open sheet.",
			InputSchema: object(props{
				"path":    str("Absolute path of the .sheetsmith file."),
				"discard": boolean("Throw away unsaved changes (ask the user first)."),
			}, "path"),
			Handler: handler(func(_ context.Context, in struct {
				Path    string `json:"path"`
				Discard bool   `json:"discard"`
			}) (*mcp.Result, error) {
				p, err := absPath(in.Path)
				if err != nil {
					return nil, err
				}
				if err := a.refuseDirty(in.Discard); err != nil {
					return nil, err
				}
				v, err := a.OpenProjectFile(p)
				res, err := a.changed(v, err)
				if err == nil {
					if missing := a.ed.MissingSources(); len(missing) > 0 {
						b := brief(v)
						b.Note = fmt.Sprintf("%d image(s) not found; the user can relink them in the window", len(missing))
						res = mcp.JSON(b)
					}
				}
				return res, err
			}),
		},
		{
			Name: "save_project", Title: "Save the project",
			Description: "Saves the sheet as a .sheetsmith project. Without path, saves to its current file. With bundle, the images are stored inside the file so it can be moved to another computer.",
			InputSchema: object(props{
				"path":      str("Absolute path to save to (\".sheetsmith\" is added if missing)."),
				"bundle":    boolean("Save a self-contained bundle."),
				"overwrite": boolean("Replace an existing file other than the sheet's own."),
			}),
			Handler: handler(func(_ context.Context, in struct {
				Path      string `json:"path"`
				Bundle    bool   `json:"bundle"`
				Overwrite bool   `json:"overwrite"`
			}) (*mcp.Result, error) {
				cur := a.ed.State().FilePath
				p := cur
				if in.Path != "" {
					var err error
					if p, err = absPath(in.Path); err != nil {
						return nil, err
					}
					if filepath.Ext(p) == "" {
						p += "." + document.FileExtension
					}
				}
				if p == "" {
					return nil, errors.New("the sheet has never been saved; give a path")
				}
				if p != cur && !in.Overwrite {
					if err := refuseOverwrite([]string{p}); err != nil {
						return nil, err
					}
				}
				if in.Bundle {
					return a.changed(a.SaveBundleFile(p))
				}
				v, err := a.ed.Save(p)
				if err == nil {
					applog.Infof("save: %s (MCP)", v.FilePath)
				}
				return a.changed(v, err)
			}),
		},
		{
			Name: "export_sheet", Title: "Export",
			Description: "Exports the sheet for printing or cutting: \"pdf\" (all pages in one file, with cut lines and marks), \"png\"/\"jpeg\" (one file per page: name-1.png, name-2.png...), \"cricut\" (PNGs for Cricut Design Space's Print Then Cut; the result's notes give the size to set there), \"svg\"/\"dxf\" cut files. Options are in get_capabilities section \"exporters\".",
			InputSchema: object(props{
				"exporter":  str("Exporter id: pdf, png, jpeg, cricut, svg or dxf."),
				"path":      str("Absolute output path; the extension is added if missing."),
				"options":   values("Exporter options, e.g. {\"dpi\":\"300\"}."),
				"overwrite": boolean("Replace existing files."),
			}, "exporter", "path"),
			Handler: handler(func(_ context.Context, in struct {
				Exporter  string        `json:"exporter"`
				Path      string        `json:"path"`
				Options   params.Values `json:"options"`
				Overwrite bool          `json:"overwrite"`
			}) (*mcp.Result, error) {
				ex, ok := export.Get(in.Exporter)
				if !ok {
					return nil, fmt.Errorf("unknown exporter %q", in.Exporter)
				}
				info := ex.Info()
				if err := checkKeys(in.Exporter+" export", info.Params, in.Options); err != nil {
					return nil, err
				}
				p, err := absPath(in.Path)
				if err != nil {
					return nil, err
				}
				if filepath.Ext(p) == "" {
					p += "." + info.Extension
				}
				if !in.Overwrite {
					if err := refuseOverwrite(exportPaths(p, a.ed.State().Pages, info.MultiPage)); err != nil {
						return nil, err
					}
				}
				vals := params.Normalize(info.Params, in.Options)
				res, err := a.exportTo(p, in.Exporter, vals)
				if err != nil {
					return nil, err
				}
				return mcp.JSON(res), nil
			}),
		},
	}
}

// exportPaths predicts the files exportTo writes for path.
func exportPaths(path string, pages int, multiPage bool) []string {
	if multiPage || pages <= 1 {
		return []string{path}
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	out := make([]string, pages)
	for i := range out {
		out[i] = fmt.Sprintf("%s-%d%s", stem, i+1, ext)
	}
	return out
}

// checkKeys rejects keys that specs don't define, since the editor would
// otherwise drop them silently and a typo would look like success.
func checkKeys(what string, specs []params.Spec, v params.Values) error {
	known := map[string]bool{}
	for _, sp := range specs {
		known[sp.Key] = true
	}
	var bad []string
	for k := range v {
		if !known[k] {
			bad = append(bad, k)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	slices.Sort(bad)
	keys := make([]string, 0, len(specs))
	for _, sp := range specs {
		keys = append(keys, sp.Key)
	}
	return fmt.Errorf("unknown %s option(s) %s; valid keys: %s", what, strings.Join(bad, ", "), strings.Join(keys, ", "))
}

func validPageSize(id string) bool {
	for _, p := range layout.Pages() {
		if p.ID == id {
			return true
		}
	}
	return false
}

// renderPage draws one page as a PNG (at 150 DPI, then scaled to fit
// maxSize) for the model to look at.
func (a *App) renderPage(ctx context.Context, page, maxSize int) (*mcp.Result, error) {
	v := a.ed.State()
	if page < 0 || page >= v.Pages {
		return nil, fmt.Errorf("page %d doesn't exist (the sheet has %d, numbered from 0)", page, v.Pages)
	}
	if maxSize == 0 {
		maxSize = 1024
	}
	maxSize = max(256, min(maxSize, 2048))
	bufs := map[int]*bytes.Buffer{}
	open := func(p int) (io.WriteCloser, error) {
		b := &bytes.Buffer{}
		bufs[p] = b
		return nopCloser{b}, nil
	}
	if _, err := a.ed.Export(ctx, "png", params.Values{"dpi": "150"}, open, nil); err != nil {
		return nil, err
	}
	b, ok := bufs[page]
	if !ok {
		return nil, errors.New("the page wasn't rendered")
	}
	img, err := png.Decode(b)
	if err != nil {
		return nil, err
	}
	sz := img.Bounds().Size()
	if scale := float64(maxSize) / float64(max(sz.X, sz.Y)); scale < 1 {
		dst := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(sz.X)*scale)), max(1, int(float64(sz.Y)*scale))))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = dst
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return &mcp.Result{Content: []mcp.Content{
		{Type: "image", Data: base64.StdEncoding.EncodeToString(out.Bytes()), MimeType: "image/png"},
		{Type: "text", Text: fmt.Sprintf("Page %d of %d (%d×%d px; page is %.0f×%.0f pt).", page, v.Pages, img.Bounds().Dx(), img.Bounds().Dy(), v.PageW, v.PageH)},
	}}, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
