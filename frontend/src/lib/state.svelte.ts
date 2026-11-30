// Global application state (Svelte 5 runes). The Go editor is the source of
// truth: every action calls the backend and replaces `view` with the result.
// Continuous edits (slider drags) update `view` optimistically and are sent
// through a latest-only queue so the UI never waits on the backend.
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { api } from './api'
import { debugLog } from './debuglog.svelte'
import type { AdjustmentInstance, Capabilities, LayoutConfig, Page, Preset, Sticker, TextLayer, Values, View } from './types'
import { themes } from './themes.svelte'
import { unitById } from './units'

export type Tool = 'select' | 'hand'

export interface Toast {
  id: number
  kind: 'info' | 'success' | 'error'
  text: string
  action?: { label: string; run: () => void }
}

interface Prefs {
  /** A theme id from the themes folder, or 'system'. */
  theme: string
  unit: string
  dockWidth: number
  /** Share of the dock's height given to the Stickers list (0..1). */
  layersRatio: number
  collapsed: Record<string, boolean>
  lastExporter: string
  exportValues: Record<string, Values>
  lastPrinter: string
  /** PDF options used for printing, kept apart from PDF export's. */
  printValues: Values
  debugOpen: boolean
  debugHeight: number
  /** Levels and sources hidden in the Debug Console (e.g. "debug", "wails"). */
  debugHide: string[]
  /** Settings: the page last shown and the tree groups the user collapsed. */
  settingsPage: string
  settingsCollapsed: string[]
}

/** Where preferences lived before settings.json; read once to migrate. */
const LEGACY_PREFS_KEY = 'sheetsmith.prefs.v1'
/** Wait this long after the last change before writing settings.json. */
const SAVE_DELAY_MS = 400
const defaultPrefs: Prefs = {
  theme: 'dark', unit: 'in', dockWidth: 320, layersRatio: 0.28, collapsed: {}, lastExporter: 'pdf', exportValues: {},
  lastPrinter: '', printValues: {}, debugOpen: false, debugHeight: 220, debugHide: [],
  settingsPage: 'appearance', settingsCollapsed: [],
}

/** Panel sizes and collapsed sections, restored by Settings › Reset Panel Layout. */
export const defaultLayoutPrefs = { dockWidth: defaultPrefs.dockWidth, layersRatio: defaultPrefs.layersRatio, collapsed: {} }

/** Fills in defaults for missing keys. Unknown keys are kept (and saved back). */
function withDefaults(saved: unknown): Prefs {
  const p: Prefs = { ...defaultPrefs, ...(saved && typeof saved === 'object' ? saved : {}) }
  // A theme that isn't installed is kept (its file may come back) and shown
  // as Dark meanwhile; see themes.resolve.
  if (typeof p.theme !== 'string' || !p.theme) p.theme = defaultPrefs.theme
  return p
}

function legacyPrefs(): Prefs | null {
  try {
    const raw = localStorage.getItem(LEGACY_PREFS_KEY)
    return raw ? withDefaults(JSON.parse(raw)) : null
  } catch {
    return null
  }
}

export const ZOOM_MIN = 0.1
export const ZOOM_MAX = 8

class AppState {
  caps = $state<Capabilities | null>(null)
  view = $state<View | null>(null)
  selection = $state<string[]>([])
  primaryId = $state<string | null>(null)
  zoom = $state(1) // screen px per point
  /** The page the user is working on: the one in the middle of the canvas
   *  after scrolling, or the last one clicked. Pasted, imported, duplicated
   *  and new text stickers go here. Read activePage, which is kept in range. */
  currentPage = $state(0)
  tool = $state<Tool>('select')
  busy = $state<string | null>(null)
  progress = $state<{ done: number; total: number } | null>(null)
  toasts = $state<Toast[]>([])
  /** Saved to settings.json in the config directory (see loadPrefs). */
  prefs = $state<Prefs>({ ...defaultPrefs })
  exportOpen = $state(false)
  printOpen = $state(false)
  settingsOpen = $state(false)
  urlOpen = $state(false)
  aboutOpen = $state(false)
  presets = $state<Preset[]>([])
  /** Incremented to ask the canvas to zoom-to-fit. */
  fitRequest = $state(0)
  systemDark = $state(true)

  primary: Sticker | null = $derived(this.view?.stickers.find((s) => s.id === this.primaryId) ?? null)
  selected: Sticker[] = $derived(this.view?.stickers.filter((s) => this.selection.includes(s.id)) ?? [])
  unit = $derived(unitById(this.prefs.unit))
  resolvedTheme: string = $derived(themes.resolve(this.prefs.theme, this.systemDark))
  title = $derived.by(() => {
    const p = this.view?.filePath
    const name = p ? p.split(/[\\/]/).pop()!.replace(/\.sheetsmith$/, '') : 'Untitled'
    return name + (this.view?.dirty ? ' •' : '')
  })

  private toastSeq = 0
  private pending = new Map<string, () => Promise<View>>()
  private inflight = new Set<string>()
  private saveTimer: ReturnType<typeof setTimeout> | undefined
  private saveFailed = false

  /**
   * Loads preferences from settings.json. Called before the UI mounts, so the
   * saved theme applies from the first frame. On first run, preferences from
   * older versions (kept in the webview's localStorage) are moved over.
   */
  async loadPrefs() {
    try {
      const saved = await api.loadSettings()
      if (saved) {
        this.prefs = withDefaults(saved)
      } else {
        const legacy = legacyPrefs()
        if (legacy) {
          this.prefs = legacy
          await api.saveSettings($state.snapshot(this.prefs))
          localStorage.removeItem(LEGACY_PREFS_KEY)
        }
      }
    } catch (e) {
      this.error(e) // e.g. settings.json was invalid and has been set aside
    }
  }

  /**
   * Loads the color themes from the themes folder (Settings › Reload Themes
   * calls it again). Files with problems are listed in the Debug Console;
   * a toast points there.
   */
  async loadThemes(reload = false) {
    try {
      const res = await themes.load()
      for (const p of res.problems) console.warn(`themes: ${p}`)
      const n = res.problems.length
      if (n) this.toast(`${n} theme problem${n === 1 ? '' : 's'} (see the Debug Console, Ctrl+J)`, 'error')
      else if (reload) this.toast(`Loaded ${res.themes.length} themes`, 'success')
    } catch (e) {
      this.error(e)
    }
  }

  /** Writes any pending preference change now (before quitting). */
  async flushPrefs() {
    if (this.saveTimer === undefined) return
    clearTimeout(this.saveTimer)
    this.saveTimer = undefined
    await this.savePrefs()
  }

  private async savePrefs() {
    try {
      await api.saveSettings($state.snapshot(this.prefs))
      this.saveFailed = false
    } catch (e) {
      if (!this.saveFailed) this.error(e) // report once, not on every change
      this.saveFailed = true
    }
  }

  async init() {
    $effect.root(() => {
      $effect(() => {
        document.documentElement.dataset.theme = this.resolvedTheme
      })
      let first = true
      $effect(() => {
        JSON.stringify(this.prefs) // track every nested preference
        if (first) return void (first = false) // just loaded; nothing changed yet
        clearTimeout(this.saveTimer)
        this.saveTimer = setTimeout(() => {
          this.saveTimer = undefined
          this.savePrefs()
        }, SAVE_DELAY_MS)
      })
    })
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    this.systemDark = mq.matches
    mq.addEventListener('change', (e) => (this.systemDark = e.matches))

    try {
      this.caps = await api.capabilities()
      this.apply(await api.state())
      this.presets = await api.listPresets()
    } catch (e) {
      this.error(e)
    }
    debugLog.connectBackend(api.logs)
    EventsOn('sources-changed', () => this.refresh())
    // An MCP client changed the document (app_mcp_tools.go).
    EventsOn('document-changed', () => this.refresh())
    EventsOn('export-progress', (p: { done: number; total: number }) => (this.progress = p))
  }

  // ---- plumbing ----

  apply(v: View) {
    this.view = v
    const ids = new Set(v.stickers.map((s) => s.id))
    if (this.selection.some((id) => !ids.has(id))) {
      this.selection = this.selection.filter((id) => ids.has(id))
    }
    if (this.primaryId && !ids.has(this.primaryId)) this.primaryId = this.selection[0] ?? null
  }

  async refresh() {
    try {
      this.apply(await api.state())
    } catch (e) {
      this.error(e)
    }
  }

  /** Run a discrete backend action that returns a View. */
  async act(fn: () => Promise<View>): Promise<View | null> {
    try {
      const v = await fn()
      this.apply(v)
      return v
    } catch (e) {
      this.error(e)
      return null
    }
  }

  /** Latest-only queue: while a call for `key` is in flight, only the newest
   * follow-up is kept, and stale responses are not applied. */
  private queue(key: string, fn: () => Promise<View>) {
    if (this.inflight.has(key)) {
      this.pending.set(key, fn)
      return
    }
    this.inflight.add(key)
    fn()
      .then((v) => {
        if (!this.pending.has(key)) this.apply(v)
      })
      .catch((e) => {
        this.error(e)
        this.refresh()
      })
      .finally(() => {
        this.inflight.delete(key)
        const next = this.pending.get(key)
        if (next) {
          this.pending.delete(key)
          this.queue(key, next)
        }
      })
  }

  toast(text: string, kind: Toast['kind'] = 'info', action?: Toast['action']) {
    const id = ++this.toastSeq
    this.toasts.push({ id, kind, text, action })
    setTimeout(() => this.dismiss(id), kind === 'error' ? 8000 : 4000)
  }

  dismiss(id: number) {
    this.toasts = this.toasts.filter((t) => t.id !== id)
  }

  error(e: unknown) {
    const msg = e instanceof Error ? e.message : String(e)
    console.error(e)
    this.toast(msg, 'error')
  }

  // ---- selection ----

  select(id: string | null, mode: 'replace' | 'toggle' | 'add' = 'replace') {
    if (id === null) {
      this.selection = []
      this.primaryId = null
      return
    }
    if (mode === 'replace') this.selection = [id]
    else if (mode === 'toggle' && this.selection.includes(id)) {
      this.selection = this.selection.filter((s) => s !== id)
      if (this.primaryId === id) this.primaryId = this.selection.at(-1) ?? null
      return
    } else if (!this.selection.includes(id)) this.selection = [...this.selection, id]
    this.primaryId = id
  }

  selectAll() {
    this.selection = this.view?.stickers.map((s) => s.id) ?? []
    this.primaryId = this.selection[0] ?? null
  }

  // ---- edits ----

  setPage(p: Page, continuous = false) {
    if (this.view) this.view.page = p
    this.queue('page', () => api.setPage(p, continuous))
  }

  setLayout(cfg: LayoutConfig, continuous = false) {
    if (this.view) this.view.layout = cfg
    this.queue('layout', () => api.setLayout(cfg, continuous))
  }

  setTransform(id: string, values: Values, continuous = false) {
    const s = this.view?.stickers.find((s) => s.id === id)
    if (s) s.transform = values
    this.queue('transform:' + id, () => api.setTransform(id, values, continuous))
  }

  setAdjustments(id: string, stack: AdjustmentInstance[], continuous = false) {
    const s = this.view?.stickers.find((s) => s.id === id)
    if (s) s.adjustments = stack
    this.queue('adjust:' + id, () => api.setAdjustments(id, $state.snapshot(stack), continuous))
  }

  setText(id: string, text: TextLayer, continuous = false) {
    const s = this.view?.stickers.find((s) => s.id === id)
    if (s) s.text = text
    this.queue('text:' + id, () => api.setText(id, $state.snapshot(text), continuous))
  }

  setStickerSize(id: string, w: number, h: number, continuous = false) {
    const s = this.view?.stickers.find((s) => s.id === id)
    if (s) s.size = w > 0 && h > 0 ? { w, h } : undefined
    this.queue('size:' + id, () => api.setStickerSize(id, w, h, continuous))
  }

  setStickerPos(id: string, x: number, y: number, page: number, continuous = false) {
    const s = this.view?.stickers.find((s) => s.id === id)
    if (s) s.pos = { x, y, page }
    this.queue('pos:' + id, () => api.setStickerPos(id, x, y, page, continuous))
  }

  /** The current layout's info (params, arrange mode). */
  get layoutInfo() {
    return this.caps?.layouts.find((l) => l.id === this.view?.layout.type)
  }

  /** currentPage, limited to the pages the sheet has. */
  get activePage() {
    return Math.max(0, Math.min(this.currentPage, (this.view?.pages ?? 1) - 1))
  }

  async importFiles(startCell = -1, paths?: string[]) {
    await this.importWith(() =>
      paths ? api.importPaths(paths, startCell) : api.importDialog(startCell, startCell < 0 ? this.activePage : -1),
    )
  }

  /** Imports from the clipboard: image data, or a web address of an image. */
  async paste(e: ClipboardEvent) {
    const data = e.clipboardData
    if (!data) return
    const file = [...data.files].find((f) => f.type.startsWith('image/') || /\.(svg|ai|pdf|psd|heic|avif)$/i.test(f.name))
    if (file) {
      e.preventDefault()
      const b64 = await new Promise<string>((resolve, reject) => {
        const r = new FileReader()
        r.onload = () => resolve(String(r.result).split(',')[1] ?? '')
        r.onerror = () => reject(r.error)
        r.readAsDataURL(file)
      })
      const name = file.name && file.name !== 'image.png' ? file.name : `pasted.${file.type.split('/')[1] || 'png'}`
      this.busy = 'Importing pasted image…'
      await this.importWith(() => api.importData(name, b64, this.activePage))
      this.busy = null
      return
    }
    const text = data.getData('text/plain').trim()
    if (/^https?:\/\/\S+$/i.test(text)) {
      e.preventDefault()
      await this.importURL(text)
    }
  }

  async importURL(url: string) {
    this.busy = 'Downloading image…'
    try {
      await this.importWith(() => api.importURL(url, this.activePage))
    } finally {
      this.busy = null
    }
  }

  private async importWith(fn: () => Promise<import('./types').ImportResult>) {
    try {
      const res = await fn()
      this.apply(res.view)
      if (res.added?.length) {
        this.selection = res.added
        this.primaryId = res.added[0]
        const off = res.view.stickers.filter((s) => res.added.includes(s.id) && !s.onSheet).length
        if (off) this.toast(`${off} image(s) didn't fit on the sheet. Add rows/columns or see Layers.`, 'info')
      }
      for (const s of res.skipped ?? []) this.toast(`Skipped ${s}`, 'error')
    } catch (e) {
      this.error(e)
    }
  }

  removeSelected() {
    if (this.selection.length) this.act(() => api.removeStickers($state.snapshot(this.selection)))
  }

  // ---- view ----

  setZoom(z: number) {
    this.zoom = Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, z))
  }
}

export const app = new AppState()
