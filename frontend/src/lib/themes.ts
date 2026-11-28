// Color themes. Each id matches a [data-theme='…'] block of tokens in
// app.css, so adding a theme is one entry here plus one CSS block.

export interface ThemeInfo {
  id: string
  label: string
  /** Shown under the name in Settings. */
  note?: string
}

export const THEMES = [
  { id: 'system', label: 'System', note: 'Dark or Light, following your desktop' },
  { id: 'dark', label: 'Dark' },
  { id: 'light', label: 'Light' },
  { id: 'nord', label: 'Nord', note: 'nordtheme.com' },
  { id: 'dracula', label: 'Dracula', note: 'draculatheme.com' },
  { id: 'challenger-deep', label: 'Challenger Deep', note: 'challenger-deep-theme.github.io' },
] as const satisfies readonly ThemeInfo[]

export type Theme = (typeof THEMES)[number]['id']

export function isTheme(id: unknown): id is Theme {
  return THEMES.some((t) => t.id === id)
}
