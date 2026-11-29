// Color themes. They are JSON files in the themes folder of the config
// directory (~/.config/sheetsmith/themes), loaded by the backend
// (internal/themes); the built-in ones are written there when missing.
// Each theme becomes a [data-theme='<id>'] block of CSS variables in a
// <style> element, so components (and the Settings previews) just use
// var(--token).
import { api } from './api'

export interface ThemeInfo {
  id: string
  name: string
  /** Shown under the name in Settings. */
  note?: string
  colorScheme: 'dark' | 'light'
  /** Token name (without "--") to CSS value. */
  colors: Record<string, string>
  builtin: boolean
}

interface ThemesResult {
  themes: ThemeInfo[]
  problems: string[]
  dir: string
}

/** The Settings choice that follows the desktop between Dark and Light. */
export const SYSTEM_THEME = 'system'
export const FALLBACK_THEME = 'dark'

const STYLE_ID = 'sheetsmith-themes'

/** The dropdown arrow for selects, drawn in the theme's dim text color. */
function selectArrow(color: string): string {
  const svg =
    `<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 6'><path d='M1 1l4 4 4-4' fill='none' ` +
    `stroke='${color}' stroke-width='1.5' stroke-linecap='round' stroke-linejoin='round'/></svg>`
  return `url("data:image/svg+xml,${encodeURIComponent(svg).replace(/'/g, '%27')}")`
}

/** The CSS for all themes. Values were checked by the backend (no ; { } etc.). */
export function themeCSS(list: ThemeInfo[]): string {
  return list
    .map((t) => {
      const vars = Object.entries(t.colors).map(([k, v]) => `  --${k}: ${v};`)
      vars.push(`  --select-arrow: ${selectArrow(t.colors['text-dim'] ?? '#999')};`)
      const sel = t.id === FALLBACK_THEME ? `:root,\n[data-theme='${t.id}']` : `[data-theme='${t.id}']`
      return `${sel} {\n  color-scheme: ${t.colorScheme};\n${vars.join('\n')}\n}`
    })
    .join('\n\n')
}

class ThemeStore {
  list = $state<ThemeInfo[]>([])
  dir = $state('')
  problems = $state<string[]>([])

  has(id: string): boolean {
    return this.list.some((t) => t.id === id)
  }

  /** The theme to show for a saved choice: System follows the desktop, and
   *  a theme whose file is gone falls back to Dark. */
  resolve(choice: string, systemDark: boolean): string {
    const id = choice === SYSTEM_THEME ? (systemDark ? 'dark' : 'light') : choice
    return this.has(id) ? id : FALLBACK_THEME
  }

  /** Loads (or reloads) the themes and installs their CSS. */
  async load(): Promise<ThemesResult> {
    const res = await api.themes()
    this.list = res.themes
    this.dir = res.dir
    this.problems = res.problems
    let el = document.getElementById(STYLE_ID) as HTMLStyleElement | null
    if (!el) {
      el = document.createElement('style')
      el.id = STYLE_ID
      document.head.prepend(el) // before app.css, which only uses the variables
    }
    el.textContent = themeCSS(res.themes)
    return res
  }
}

export const themes = new ThemeStore()
