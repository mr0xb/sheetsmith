// Physical units. Lengths are stored in PDF points (72 per inch) everywhere;
// these helpers convert for display only. Add a unit by adding an entry.

export interface Unit { id: string; label: string; perPt: number; decimals: number; step: number }

export const UNITS: Unit[] = [
  { id: 'in', label: 'in', perPt: 1 / 72, decimals: 3, step: 0.0625 },
  { id: 'mm', label: 'mm', perPt: 25.4 / 72, decimals: 1, step: 0.5 },
  { id: 'cm', label: 'cm', perPt: 2.54 / 72, decimals: 2, step: 0.05 },
  { id: 'pt', label: 'pt', perPt: 1, decimals: 1, step: 1 },
]

export function unitById(id: string): Unit {
  return UNITS.find((u) => u.id === id) ?? UNITS[0]
}

export function fromPt(pt: number, u: Unit): number {
  return +(pt * u.perPt).toFixed(u.decimals)
}

export function toPt(v: number, u: Unit): number {
  return v / u.perPt
}

export function formatLength(pt: number, u: Unit): string {
  return `${fromPt(pt, u)} ${u.label}`
}
