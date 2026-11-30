// Command registry. Menus, keyboard shortcuts, context menus and toolbar
// buttons all refer to commands by ID, so a new action is defined once here
// (or registered from anywhere with registerCommands) and is available
// everywhere.
import { BrowserOpenURL, Quit } from '../../wailsjs/runtime/runtime'
import { openCricutExport } from './cricut.svelte'
import { api } from './api'
import { printAlign } from './printAlign.svelte'
import { confirmDiscard } from './confirm.svelte'
import { app } from './state.svelte'
import { updates } from './updates.svelte'

export interface Command {
  id: string
  label: string
  /** e.g. "Mod+Shift+S". Mod = Ctrl, or ⌘ on macOS. */
  shortcut?: string
  run: () => void
  enabled?: () => boolean
  checked?: () => boolean
  /** Makes the item open a submenu listing these command IDs ('-' = separator). */
  submenu?: () => string[]
  /** Called when the submenu opens (e.g. to refresh its contents). */
  onSubmenuOpen?: () => void
  /** Secondary text shown dimmed where the shortcut goes, e.g. a folder. */
  detail?: () => string
  /** Tooltip for the menu item. */
  tooltip?: () => string
}

export const REPO_URL = 'https://github.com/mr0xb/sheetsmith'

const registry = new Map<string, Command>()

export function registerCommands(...cmds: Command[]) {
  for (const c of cmds) registry.set(c.id, c)
}

export function getCommand(id: string): Command | undefined {
  return registry.get(id)
}

export function runCommand(id: string) {
  const c = registry.get(id)
  if (c && (c.enabled?.() ?? true)) c.run()
}

export const isMac = navigator.platform.toUpperCase().includes('MAC')

export function formatShortcut(s?: string): string {
  if (!s) return ''
  return s
    .split('+')
    .map((k) => (k === 'Mod' ? (isMac ? '⌘' : 'Ctrl') : k === 'Shift' && isMac ? '⇧' : k === 'Alt' && isMac ? '⌥' : k))
    .join(isMac ? '' : '+')
}

function matches(e: KeyboardEvent, shortcut: string): boolean {
  const parts = shortcut.split('+')
  const key = parts.pop()!.toLowerCase()
  const mod = parts.includes('Mod')
  if (mod !== (isMac ? e.metaKey : e.ctrlKey)) return false
  if (parts.includes('Shift') !== e.shiftKey) return false
  if (parts.includes('Alt') !== e.altKey) return false
  const k = e.key.toLowerCase()
  return k === key || (key === 'plus' && (k === '+' || k === '=')) || (key === 'del' && (k === 'delete' || k === 'backspace'))
}

/** Global keydown handler; ignores plain keys while typing in a field. */
export function handleKeydown(e: KeyboardEvent) {
  // An open menu or dialog handles its own keys (Escape closes it).
  if (document.querySelector('[role=menu], [role=dialog]')) return
  const t = e.target as HTMLElement
  const typing = t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)
  for (const c of registry.values()) {
    if (!c.shortcut || !matches(e, c.shortcut)) continue
    // While typing, let the field handle its own keys (undo, delete...),
    // except for document-level shortcuts like save/export.
    if (typing && !/^Mod\+(Shift\+)?[SOEPNIJ]$/.test(c.shortcut)) return
    e.preventDefault()
    runCommand(c.id)
    return
  }
}

const hasDoc = () => !!app.view
const hasSel = () => !!app.primary
const hasStickers = () => (app.view?.stickers.length ?? 0) > 0

function patchTransform(fn: (t: Record<string, unknown>) => void) {
  for (const s of app.selected) {
    const t = { ...$snapshot(s.transform) }
    fn(t)
    app.setTransform(s.id, t)
  }
}
const $snapshot = <T>(v: T): T => JSON.parse(JSON.stringify(v))

const rotateBy = (deg: number) =>
  patchTransform((t) => {
    let r = (Number(t.rotation) || 0) + deg
    if (r > 180) r -= 360
    if (r < -180) r += 360
    t.rotation = r
  })

registerCommands(
  // File
  {
    id: 'file.new', label: 'New Sheet', shortcut: 'Mod+N',
    run: async () => (await confirmDiscard('starting a new sheet')) && app.act(api.newDocument),
  },
  {
    id: 'file.open', label: 'Open…', shortcut: 'Mod+O',
    run: async () => (await confirmDiscard('opening another sheet')) && app.act(api.openProject),
  },
  { id: 'file.save', label: 'Save', shortcut: 'Mod+S', run: () => app.act(api.saveProject), enabled: hasDoc },
  { id: 'file.saveAs', label: 'Save As…', shortcut: 'Mod+Shift+S', run: () => app.act(api.saveProjectAs), enabled: hasDoc },
  { id: 'file.import', label: 'Import Images…', shortcut: 'Mod+I', run: () => app.importFiles(-1) },
  { id: 'file.importURL', label: 'Import from Web Address…', shortcut: 'Mod+Shift+I', run: () => (app.urlOpen = true) },
  { id: 'file.export', label: 'Export…', shortcut: 'Mod+E', run: () => (app.exportOpen = true), enabled: hasStickers },
  { id: 'file.exportCricut', label: 'Export for Cricut…', run: openCricutExport, enabled: hasStickers },
  { id: 'file.print', label: 'Print…', shortcut: 'Mod+P', run: () => (app.printOpen = true), enabled: hasStickers },
  {
    id: 'file.printTestPage', label: 'Print Alignment Test Page…', enabled: hasDoc,
    run: () => ((printAlign.open = true), (app.printOpen = true)),
  },
  { id: 'app.settings', label: 'Settings…', shortcut: 'Mod+,', run: () => (app.settingsOpen = true) },
  { id: 'app.quit', label: 'Quit', shortcut: 'Mod+Q', run: () => void app.flushPrefs().finally(Quit) },

  // Edit
  { id: 'edit.undo', label: 'Undo', shortcut: 'Mod+Z', run: () => app.act(api.undo), enabled: () => !!app.view?.canUndo },
  { id: 'edit.redo', label: 'Redo', shortcut: 'Mod+Shift+Z', run: () => app.act(api.redo), enabled: () => !!app.view?.canRedo },
  { id: 'edit.redoAlt', label: 'Redo', shortcut: 'Mod+Y', run: () => app.act(api.redo), enabled: () => !!app.view?.canRedo },
  { id: 'edit.selectAll', label: 'Select All', shortcut: 'Mod+A', run: () => app.selectAll(), enabled: hasStickers },
  { id: 'edit.deselect', label: 'Deselect', shortcut: 'Escape', run: () => app.select(null) },

  // Sticker
  { id: 'sticker.delete', label: 'Delete', shortcut: 'Del', run: () => app.removeSelected(), enabled: hasSel },
  { id: 'sticker.duplicate', label: 'Duplicate', shortcut: 'Mod+D', run: () => app.act(() => api.duplicate(app.primaryId!, false, app.activePage)), enabled: hasSel },
  { id: 'sticker.fill', label: 'Fill Empty Cells With Copies', shortcut: 'Mod+Shift+D', run: () => app.act(() => api.duplicate(app.primaryId!, true, app.activePage)), enabled: hasSel },
  { id: 'sticker.rotateLeft', label: 'Rotate 90° Left', shortcut: 'Mod+[', run: () => rotateBy(-90), enabled: hasSel },
  { id: 'sticker.rotateRight', label: 'Rotate 90° Right', shortcut: 'Mod+]', run: () => rotateBy(90), enabled: hasSel },
  { id: 'sticker.flipH', label: 'Flip Horizontal', run: () => patchTransform((t) => (t.flipH = !t.flipH)), enabled: hasSel },
  { id: 'sticker.flipV', label: 'Flip Vertical', run: () => patchTransform((t) => (t.flipV = !t.flipV)), enabled: hasSel },
  {
    id: 'sticker.resetTransform', label: 'Reset Placement', enabled: hasSel,
    run: () => {
      const defs = Object.fromEntries((app.caps?.transform ?? []).map((s) => [s.key, s.default]))
      for (const s of app.selected) app.setTransform(s.id, { ...defs })
    },
  },
  {
    id: 'sticker.copyAdjustments', label: 'Copy Adjustments to Selected', enabled: () => app.selection.length > 1,
    run: () => app.act(() => api.copySettings(app.primaryId!, app.selection.filter((id) => id !== app.primaryId), false, true)),
  },
  {
    id: 'sticker.copyAll', label: 'Copy Placement + Adjustments to Selected', enabled: () => app.selection.length > 1,
    run: () => app.act(() => api.copySettings(app.primaryId!, app.selection.filter((id) => id !== app.primaryId), true, true)),
  },
  {
    id: 'sticker.copyBorder', label: "Apply This Sticker's Border to Selected", enabled: () => app.selection.length > 1,
    run: () => {
      // Copies only the Border group's settings, leaving each sticker's zoom/pan alone.
      const keys = (app.caps?.transform ?? []).filter((s) => s.group === 'Border').map((s) => s.key)
      const from = app.primary!.transform
      for (const s of app.selected) {
        if (s.id === app.primaryId) continue
        const t = { ...$snapshot(s.transform) }
        for (const k of keys) t[k] = from[k]
        app.setTransform(s.id, t)
      }
    },
  },
  {
    id: 'sticker.clearAdjustments', label: 'Clear Adjustments', enabled: hasSel,
    run: () => app.selected.forEach((s) => app.setAdjustments(s.id, [])),
  },
  { id: 'sheet.arrange', label: 'Auto-Arrange / Re-pack Stickers', run: () => app.act(api.autoArrange), enabled: hasStickers },
  { id: 'page.add', label: 'Add Page', run: () => app.act(api.addPage), enabled: () => app.view?.arrange !== 'pack' },
  { id: 'page.removeEmpty', label: 'Remove Empty Pages', run: () => app.act(api.removeEmptyPages), enabled: () => (app.view?.pages ?? 1) > 1 },

  // View
  { id: 'view.zoomIn', label: 'Zoom In', shortcut: 'Mod+plus', run: () => app.setZoom(app.zoom * 1.25) },
  { id: 'view.zoomOut', label: 'Zoom Out', shortcut: 'Mod+-', run: () => app.setZoom(app.zoom / 1.25) },
  { id: 'view.fit', label: 'Fit Page in Window', shortcut: 'Mod+0', run: () => app.fitRequest++ },
  { id: 'view.actual', label: 'Actual Size (100%)', shortcut: 'Mod+1', run: () => app.setZoom(96 / 72) },
  {
    id: 'view.debugConsole', label: 'Debug Console', shortcut: 'Mod+J',
    run: () => (app.prefs.debugOpen = !app.prefs.debugOpen), checked: () => app.prefs.debugOpen,
  },
  { id: 'tool.select', label: 'Select Tool', shortcut: 'V', run: () => (app.tool = 'select'), checked: () => app.tool === 'select' },
  { id: 'tool.hand', label: 'Hand Tool', shortcut: 'H', run: () => (app.tool = 'hand'), checked: () => app.tool === 'hand' },

  // Help
  {
    id: 'help.formats', label: 'Supported Formats',
    run: () => app.toast('Supported: ' + (app.caps?.formats.map((f) => f.name).join(', ') ?? ''), 'info'),
  },
  { id: 'help.github', label: 'Sheetsmith on GitHub', run: () => BrowserOpenURL(REPO_URL) },
  { id: 'help.issue', label: 'Report a Problem…', run: () => BrowserOpenURL(REPO_URL + '/issues/new') },
  { id: 'help.update', label: 'Check for Updates…', run: () => updates.show() },
  { id: 'help.about', label: 'About Sheetsmith', run: () => (app.aboutOpen = true) },
)

/** Menu bar definition: command IDs, '-' for separators. */
export const menus: { label: string; items: string[] }[] = [
  {
    label: 'File',
    items: [
      'file.new', 'file.open', 'file.recent', '-', 'file.save', 'file.saveAs', 'file.saveBundle', '-', 'file.import', 'file.importURL', 'file.mailMerge',
      'file.relink', '-', 'file.export', 'file.exportCricut', 'file.print', 'file.printTestPage', '-', 'app.quit',
    ],
  },
  { label: 'Edit', items: ['edit.undo', 'edit.redo', '-', 'edit.selectAll', 'edit.deselect', '-', 'sticker.delete', '-', 'app.settings'] },
  {
    label: 'Sticker',
    items: [
      'sticker.addText', 'sticker.editText', '-', 'sticker.duplicate', 'sticker.fill', '-', 'sticker.rotateLeft', 'sticker.rotateRight', 'sticker.flipH', 'sticker.flipV',
      'sticker.resetTransform', '-', 'sticker.copyBorder', 'sticker.copyAdjustments', 'sticker.copyAll', 'sticker.clearAdjustments', '-', 'sheet.arrange', 'page.add', 'page.removeEmpty',
    ],
  },
  { label: 'View', items: ['view.zoomIn', 'view.zoomOut', 'view.fit', 'view.actual', '-', 'view.debugConsole'] },
  { label: 'Help', items: ['help.formats', '-', 'help.github', 'help.issue', '-', 'help.update', 'help.about'] },
]

/** Right-click menu for a sticker. */
export const stickerContextMenu = [
  'sticker.duplicate', 'sticker.fill', '-', 'sticker.rotateLeft', 'sticker.rotateRight', 'sticker.flipH', 'sticker.flipV',
  'sticker.resetTransform', '-', 'sticker.copyBorder', 'sticker.copyAdjustments', 'sticker.clearAdjustments', '-', 'sticker.delete',
]
