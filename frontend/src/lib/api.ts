// Typed access to the Go methods bound by Wails (app.go). Wails also
// generates frontend/wailsjs/go/main/App.{js,d.ts}; calling through
// window.go directly keeps the frontend buildable without that step.
import type {
  AboutInfo, AdjustmentInstance, Capabilities, ExportResult, ImportResult, LayoutConfig, MergePreview, MergeRequest, MergeResult, Page,
  Preset, Printer, PrintResult, PrintSettings, TextLayer, TextOptions, Values, View,
} from './types'
import { debugLog } from './debuglog.svelte'

type Fn = (...args: any[]) => Promise<any>

export function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const app = (window as any).go?.main?.App as Record<string, Fn> | undefined
  if (!app?.[method]) {
    return Promise.reject(new Error(`Backend method ${method} is unavailable (run with "wails dev")`))
  }
  return debugLog.traceCall(method, args, () => app[method](...args))
}

export interface MCPStatus {
  enabled: boolean
  running: boolean
  /** Listen address: 127.0.0.1 (this computer only), 0.0.0.0 (all networks) or one IP. */
  host: string
  port: number
  /** Other machines can connect (host isn't loopback). */
  network: boolean
  /** URL to use on this computer. */
  url: string
  /** URLs other machines can use (empty unless network). */
  networkUrls: string[]
  /** Suggested listen addresses. */
  addresses: string[]
  token: string
  error?: string
  tools: number
}

export const api = {
  capabilities: () => call<Capabilities>('Capabilities'),
  about: () => call<AboutInfo>('About'),
  /** Asks GitHub for the latest release (only when the user asks). */
  checkForUpdates: () => call<import('./updates.svelte').UpdateResult>('CheckForUpdates'),
  state: () => call<View>('State'),
  newDocument: () => call<View>('NewDocument'),
  openProject: () => call<View>('OpenProject'),
  saveProject: () => call<View>('SaveProject'),
  saveProjectAs: () => call<View>('SaveProjectAs'),
  /** Saves the project with copies of its images in one file (app_projects.go). */
  saveBundleAs: () => call<View>('SaveBundleAs'),
  saveBundleFile: (path: string) => call<View>('SaveBundleFile', path),
  openProjectFile: (path: string) => call<View>('OpenProjectFile', path),
  missingSources: () => call<import('./types').MissingSource[]>('MissingSources'),
  relinkDialog: (source: string) => call<import('./types').RelinkResult>('RelinkDialog', source),
  relinkPath: (source: string, path: string) => call<import('./types').RelinkResult>('RelinkPath', source, path),
  undo: () => call<View>('Undo'),
  redo: () => call<View>('Redo'),

  /** page: the page new stickers should go on (-1 = none), see AppState.activePage. */
  importDialog: (startCell: number, page: number) => call<ImportResult>('ImportDialog', startCell, page),
  importPaths: (paths: string[], startCell: number) => call<ImportResult>('ImportPaths', paths, startCell),
  importData: (name: string, base64: string, page: number) => call<ImportResult>('ImportData', name, base64, page),
  importURL: (url: string, page: number) => call<ImportResult>('ImportURL', url, page),

  setPage: (p: Page, continuous: boolean) => call<View>('SetPage', p, continuous),
  setLayout: (cfg: LayoutConfig, continuous: boolean) => call<View>('SetLayout', cfg, continuous),
  setTransform: (id: string, v: Values, continuous: boolean) => call<View>('SetTransform', id, v, continuous),
  setAdjustments: (id: string, stack: AdjustmentInstance[], continuous: boolean) =>
    call<View>('SetAdjustments', id, stack, continuous),
  newAdjustment: (type: string) => call<AdjustmentInstance>('NewAdjustment', type),

  rename: (id: string, name: string) => call<View>('Rename', id, name),
  moveSticker: (id: string, cell: number) => call<View>('MoveSticker', id, cell),
  removeStickers: (ids: string[]) => call<View>('RemoveStickers', ids),
  duplicate: (id: string, fill: boolean, page: number) => call<View>('Duplicate', id, fill, page),
  autoArrange: () => call<View>('AutoArrange'),
  copySettings: (from: string, to: string[], transform: boolean, adjustments: boolean) =>
    call<View>('CopySettings', from, to, transform, adjustments),

  export: (exporterId: string, v: Values) => call<ExportResult>('Export', exporterId, v),
  /** Opens the sheet as a PDF in the system viewer (fallback print path). */
  print: (v: Values) => call<ExportResult>('Print', v),
  printers: () => call<Printer[]>('Printers'),
  printTo: (printer: string, copies: number, v: Values) => call<PrintResult>('PrintTo', printer, copies, v),
  /** Print options saved per printer; printer '' = the defaults (PDF viewer). */
  printSettings: () => call<PrintSettings>('PrintSettings'),
  savePrintSettings: (printer: string, v: Values) => call<void>('SavePrintSettings', printer, v),
  /** Applies a test-page measurement (points; + = too far right / too low) and saves the printer's new options. */
  correctAlignment: (printer: string, v: Values, right: number, down: number) =>
    call<Values>('CorrectAlignment', printer, v, right, down),
  printTestPage: (printer: string, v: Values) => call<PrintResult>('PrintTestPage', printer, v),
  openTestPage: (printer: string, v: Values) => call<void>('OpenTestPage', printer, v),

  addPage: () => call<View>('AddPage'),
  removePage: (page: number) => call<View>('RemovePage', page),
  removeEmptyPages: () => call<View>('RemoveEmptyPages'),
  setStickerSize: (id: string, w: number, h: number, continuous: boolean) =>
    call<View>('SetStickerSize', id, w, h, continuous),
  setStickerPos: (id: string, x: number, y: number, page: number, continuous: boolean) =>
    call<View>('SetStickerPos', id, x, y, page, continuous),

  listPresets: () => call<Preset[]>('ListPresets'),
  savePreset: (name: string, stack: AdjustmentInstance[]) => call<Preset[]>('SavePreset', name, stack),
  deletePreset: (name: string) => call<Preset[]>('DeletePreset', name),
  applyPreset: (ids: string[], name: string, append: boolean) => call<View>('ApplyPreset', ids, name, append),

  saveTemplate: (name: string) => call<Capabilities>('SaveTemplate', name),
  deleteTemplate: (id: string) => call<Capabilities>('DeleteTemplate', id),
  pickFile: (title: string, exts: string[]) => call<string>('PickFile', title, exts),
  showInFolder: (path: string) => call<void>('ShowInFolder', path),

  textOptions: () => call<TextOptions>('TextOptions'),
  addText: (startCell: number, page: number) => call<ImportResult>('AddText', startCell, page),
  setText: (id: string, t: TextLayer, continuous: boolean) => call<View>('SetText', id, t, continuous),
  previewMerge: (req: MergeRequest) => call<MergePreview>('PreviewMerge', req),
  merge: (req: MergeRequest) => call<MergeResult>('Merge', req),
  remerge: (id: string) => call<MergeResult>('Remerge', id),
  /** File › Open Recent (app_recent.go). */
  recentFiles: () => call<import('./recent.svelte').RecentFile[]>('RecentFiles'),
  addRecent: (path: string) => call<import('./recent.svelte').RecentFile[]>('AddRecent', path),
  clearRecent: () => call<import('./recent.svelte').RecentFile[]>('ClearRecent'),
  openRecent: (path: string) => call<View>('OpenRecent', path),

  /** UI preferences from settings.json in the config directory; null before the first save. */
  loadSettings: () => call<Record<string, unknown> | null>('LoadSettings'),
  saveSettings: (s: object) => call<void>('SaveSettings', s),
  /** Color themes from the themes folder (app_themes.go). */
  themes: () => call<{ themes: import('./themes.svelte').ThemeInfo[]; problems: string[]; dir: string }>('Themes'),
  openThemesFolder: () => call<void>('OpenThemesFolder'),
  /** Local MCP server (app_mcp.go). */
  mcpStatus: () => call<MCPStatus>('MCPStatus'),
  setMCP: (enabled: boolean, host: string, port: number) => call<MCPStatus>('SetMCP', enabled, host, port),
  regenerateMCPToken: () => call<MCPStatus>('RegenerateMCPToken'),
  /** Recent backend log entries (the Debug Console's backlog). */
  logs: () => call<any[]>('Logs'),

  /** Unsaved work left by a session that didn't quit normally (app_autosave.go). */
  recoverableAutosaves: () => call<import('./recovery.svelte').Recoverable[]>('RecoverableAutosaves'),
  restoreAutosave: (id: string) => call<View>('RestoreAutosave', id),
  discardAutosave: (id: string) => call<void>('DiscardAutosave', id),
}

/** URL of a sticker preview rendered by Go at `scale` pixels per point. */
export function previewURL(id: string, key: string, scale: number): string {
  return `/preview/${encodeURIComponent(id)}?s=${scale}&k=${key}`
}
