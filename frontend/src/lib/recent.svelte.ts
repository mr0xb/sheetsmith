// File › Open Recent. The list lives in recent.json in the config folder
// (internal/recent). A file is recorded whenever the open document's file
// changes (opened, saved under a new name...), however that happened.
import { untrack } from 'svelte'
import { api } from './api'
import { registerCommands, type Command } from './commands'
import { confirmDiscard } from './confirm.svelte'
import { app } from './state.svelte'

/** Mirrors recent.Entry in internal/recent. */
export interface RecentFile { path: string; name: string; dir: string; usedAt: string }

/** Matches recent.Max in Go. */
const MAX = 10

export const recent = $state({
  files: [] as RecentFile[],
  /** Incremented to open File › Open Recent from the keyboard (TitleBar watches it). */
  menuRequest: 0,
})

async function update(fn: () => Promise<RecentFile[]>) {
  try {
    recent.files = (await fn()) ?? []
  } catch (e) {
    console.warn('recent files:', e)
  }
}

const refresh = () => update(api.recentFiles)

async function open(path: string) {
  if (!(await confirmDiscard('opening another sheet'))) return
  const v = await app.act(() => api.openRecent(path))
  if (!v) refresh() // a missing file was dropped from the list
}

/** The last two folders of a path, e.g. "…/Stickers/2025". */
function shortDir(dir: string): string {
  const parts = dir.split(/[\\/]/).filter(Boolean)
  return parts.length > 2 ? '…/' + parts.slice(-2).join('/') : dir
}

const entryCommands: Command[] = Array.from({ length: MAX }, (_, i) => ({
  id: `recent.${i}`,
  get label() {
    return recent.files[i]?.name ?? ''
  },
  detail: () => shortDir(recent.files[i]?.dir ?? ''),
  tooltip: () => recent.files[i]?.path ?? '',
  run: () => {
    const f = recent.files[i]
    if (f) open(f.path)
  },
}))

registerCommands(
  {
    id: 'file.recent', label: 'Open Recent', shortcut: 'Mod+Shift+O',
    run: () => recent.menuRequest++,
    submenu: () =>
      recent.files.length
        ? [...recent.files.map((_, i) => `recent.${i}`), '-', 'recent.clear']
        : ['recent.none', '-', 'recent.clear'],
    onSubmenuOpen: refresh,
  },
  ...entryCommands,
  { id: 'recent.none', label: 'No Recent Files', run: () => {}, enabled: () => false },
  { id: 'recent.clear', label: 'Clear Recent', run: () => update(api.clearRecent), enabled: () => recent.files.length > 0 },
)

$effect.root(() => {
  let loaded = false
  let last = ''
  $effect(() => {
    const view = app.view
    if (!view) return
    const path = view.filePath
    untrack(() => {
      if (!loaded) {
        loaded = true // the backend is up: load the list once
        if (!path) refresh()
      }
      if (path && path !== last) update(() => api.addRecent(path))
      last = path
    })
  })
})
