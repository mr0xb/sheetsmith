// TypeScript mirrors of the Go types sent over the Wails bridge.
// Keep in sync with internal/params, internal/layout, internal/editor, app.go.

export type Kind = 'slider' | 'number' | 'length' | 'toggle' | 'select' | 'color' | 'curve' | 'file'

export interface Option { value: string; label: string }

export interface Spec {
  key: string
  label: string
  kind: Kind
  default: unknown
  min?: number
  max?: number
  step?: number
  unit?: string
  group?: string
  options?: Option[]
  help?: string
  showIf?: { key: string; in: string[] }
}

export type Values = Record<string, unknown>

export interface FormatInfo { id: string; name: string; extensions: string[]; vector: boolean }
export interface AdjustmentInfo { id: string; name: string; category: string; params: Spec[] }
export interface LayoutInfo { id: string; name: string; params: Spec[]; arrange?: '' | 'pack' | 'free' }
export interface PageSize { id: string; name: string; group: string; w: number; h: number }
export interface ExporterInfo { id: string; name: string; extension: string; params: Spec[]; multiPage: boolean }

export interface Capabilities {
  formats: FormatInfo[]
  adjustments: AdjustmentInfo[]
  layouts: LayoutInfo[]
  pages: PageSize[]
  exporters: ExporterInfo[]
  transform: Spec[]
  platform: string
}

export interface Page {
  sizeId: string
  landscape: boolean
  customW: number
  customH: number
  background: string
}

export interface LayoutConfig { type: string; values: Values }

export type Shape = 'rect' | 'rounded' | 'ellipse' | 'hexagon'

export interface Rect { x: number; y: number; w: number; h: number }
export interface Cell {
  index: number
  page: number
  rect: Rect // cut line
  shape: Shape
  radius: number
  bleed: number
  points?: [number, number][] // polygon outline (hexagon)
  rotated?: boolean // turned a quarter turn clockwise by auto-pack; rect is the footprint
}

export interface AdjustmentInstance { id: string; type: string; enabled: boolean; values: Values }

export interface Sticker {
  id: string
  name: string
  source: string
  cell: number
  transform: Values
  adjustments: AdjustmentInstance[]
  size?: { w: number; h: number } // own size (item layouts)
  pos?: { x: number; y: number; page: number } // free placement
  /** Text layer: text stickers have it and no source; on an image it's drawn on top. */
  text?: TextLayer
  /** On a mail merge template: its data file and options. */
  merge?: MergeSettings
  /** On a label made by mail merge: its template and data row. */
  mergedFrom?: { template: string; row: number }
  previewKey: string
  status: 'loading' | 'ready' | 'error'
  error?: string
  /** Non-fatal import note, e.g. SVG text that couldn't be drawn. */
  warning?: string
  onSheet: boolean
  /** Source pixels per printed inch (0 = unknown, off the sheet, or vector). See lib/resolution.ts. */
  effectiveDpi: number
  dpiWarning?: 'low' | 'very-low'
  vector?: boolean
}

export interface View {
  page: Page
  layout: LayoutConfig
  pageW: number
  pageH: number
  pages: number
  perPage: number
  arrange: '' | 'pack' | 'free'
  cells: Cell[]
  stickers: Sticker[]
  canUndo: boolean
  canRedo: boolean
  filePath: string
  dirty: boolean
  /** The file is a bundle: the project plus copies of its images. */
  bundle: boolean
}

export interface TextLayer { text: string; font: string; style: Values }
export interface FontFamily { name: string; builtin: boolean; styles: string[] }
export interface TextOptions { style: Spec[]; fonts: FontFamily[]; defaultFont: string }

export interface MergeSettings {
  path: string
  delimiter: string // auto , ; \t |
  header: 'auto' | 'yes' | 'no'
  startCell: number
  copies: number
  imageColumn?: string
  keepEmptyLines?: boolean
}
export interface MergeRequest extends MergeSettings { template: string; text?: string }
export interface MergePreview {
  columns: string[]
  rows: string[][]
  rowCount: number
  delimiter: string
  hasHeader: boolean
  encoding: string
  text: string
  placeholders: string[]
  missing: string[]
  samples: string[]
  labels: number
  firstCell: number
  lastCell: number
  pages: number
  perPage: number
  warnings: string[]
}
export interface MergeResult { view: View; template: string; labels: number; warnings: string[] | null }

export interface ImportResult { view: View; added: string[]; skipped: string[] }

/** An image the open project uses that isn't on disk (internal/editor/projects.go). */
export interface MissingSource { source: string; name: string; stickers: string[] }
export interface RelinkResult { view: View; relinked: number; missing: MissingSource[] }

export interface AboutInfo {
  name: string
  version: string
  build: string
  commit: string
  date: string
  modified: boolean
  go: string
  wails: string
  platform: string
  repoUrl: string
  copyright: string
}

export interface Preset { name: string; builtin?: boolean; adjustments: AdjustmentInstance[] }

export interface ExportResult {
  paths: string[] | null
  warnings: string[] | null
  /** What to do next with the files (e.g. Cricut Design Space steps). */
  notes?: string[] | null
}
export interface Printer { name: string; default: boolean }
export interface PrintResult { job: string; warnings: string[] | null }
/** Print options per printer (printers.json; see internal/printing/settings.go). */
export interface PrintSettings { default: Values | null; printers: Record<string, Values> | null }
