// Cricut Print Then Cut check for the current sheet, kept up to date by
// components/CricutGuide.svelte (mounted with the canvas) while the
// last-used export format has Marks set to "Cricut Print Then Cut".
import type { Rect } from './types'

export interface CricutGuide {
  supported: boolean
  paper: { name: string; maxW: number; maxH: number }
  pages: { area: Rect; fits: boolean }[]
}

export const cricut = $state<{ guide: CricutGuide | null; legacy: boolean }>({ guide: null, legacy: false })

const inches = (pt: number) => +(pt / 72).toFixed(2)

/** The area's size, e.g. "7.44 × 9.94 in". */
export function cricutSize(g: CricutGuide): string {
  return `${inches(g.paper.maxW)} × ${inches(g.paper.maxH)} in`
}

/** A one-line problem to show before exporting, or '' when the sheet fits. */
export function cricutProblem(): string {
  const g = cricut.guide
  if (!g) return ''
  if (!g.supported) return `Cricut Print Then Cut needs ${cricut.legacy ? 'Letter or A4' : 'Letter, A4, Legal, Tabloid or A3'} paper.`
  const bad = g.pages.flatMap((p, i) => (p.fits ? [] : [i + 1]))
  if (!bad.length) return ''
  const where = g.pages.length > 1 ? ` on page ${bad.join(', ')}` : ''
  return `The stickers${where} don't fit Cricut's ${cricutSize(g)} Print Then Cut area, so Design Space would shrink them.`
}
