// Shared with the command registry: File › Printer Alignment Test Page…
// opens the Print dialog with its alignment panel expanded.
export const printAlign = $state({ open: false })

/**
 * Parses a measured distance: decimals ("1.5", "1,5") or inch fractions as
 * read off a ruler ("3/32", "1 1/16"). Returns NaN if it isn't a number.
 */
export function parseMeasure(text: string): number {
  const s = text.trim().replace(',', '.')
  if (s === '') return 0
  const m = /^(\d+(?:\.\d*)?\s+)?(\d+)\s*\/\s*(\d+)$/.exec(s)
  if (m) {
    const den = Number(m[3])
    return den ? Number(m[1] ?? 0) + Number(m[2]) / den : NaN
  }
  return /^\d*\.?\d+$|^\d+\.$/.test(s) ? Number(s) : NaN
}
