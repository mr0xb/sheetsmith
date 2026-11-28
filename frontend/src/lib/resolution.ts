// Effective print resolution of stickers. Go decides each sticker's level
// (StickerView.dpiWarning, internal/editor/resolution.go); these copies of
// its thresholds are only for wording, and a Go test keeps them in sync.
import type { Sticker } from './types'

export const LOW_DPI = 150
export const VERY_LOW_DPI = 100

/** Stickers on the sheet that will print below LOW_DPI. */
export function lowResStickers(stickers: Sticker[] | undefined): Sticker[] {
  return (stickers ?? []).filter((s) => s.onSheet && s.dpiWarning)
}

/** One-line summary for the Export and Print dialogs, or '' if all is well. */
export function lowResSummary(stickers: Sticker[] | undefined): string {
  const low = lowResStickers(stickers)
  if (!low.length) return ''
  const very = low.filter((s) => s.dpiWarning === 'very-low').length
  const n = low.length
  let msg = `${n} sticker${n === 1 ? '' : 's'} will print below ${LOW_DPI} DPI`
  if (very) msg += very === n ? ` (under ${VERY_LOW_DPI} DPI, visibly blurry)` : ` (${very} under ${VERY_LOW_DPI} DPI)`
  return `${msg} and may look soft. Use a larger image, zoom out, or print smaller.`
}

/** Tooltip/label text for one sticker's resolution. */
export function dpiLabel(s: Sticker): string {
  if (s.vector) return 'Vector artwork: no pixel limit'
  if (!s.effectiveDpi) return ''
  const base = `Prints at about ${s.effectiveDpi} DPI`
  if (s.dpiWarning === 'very-low') return `${base}: below ${VERY_LOW_DPI} DPI, it will look blurry or pixelated`
  if (s.dpiWarning === 'low') return `${base}: below ${LOW_DPI} DPI, it may look soft`
  return base
}
