// Bundles (a project plus copies of its images, in one file) and relinking
// images that have moved. Registers the File menu commands and, whenever a
// different project file is opened, checks for missing images and offers to
// relink them.
import { untrack } from 'svelte'
import { api } from './api'
import { registerCommands } from './commands'
import { app } from './state.svelte'
import type { MissingSource } from './types'

export const relink = $state({
  open: false,
  missing: [] as MissingSource[],
  /** Source being located right now (its button shows busy). */
  locating: '',
})

export async function openRelink() {
  relink.open = true
  await refreshMissing()
}

export function closeRelink() {
  relink.open = false
}

async function refreshMissing() {
  try {
    relink.missing = await api.missingSources()
  } catch (e) {
    app.error(e)
  }
}

/** Asks where a missing image is now; images with the same names in that folder are relinked too. */
export async function locate(source: string) {
  relink.locating = source
  try {
    const r = await api.relinkDialog(source)
    app.apply(r.view)
    relink.missing = r.missing
    if (r.relinked) {
      const rest = r.missing.length ? `; ${r.missing.length} still missing` : ''
      app.toast(`Relinked ${r.relinked} image${r.relinked === 1 ? '' : 's'}${rest}. Save to keep the new locations.`, 'success')
      if (!r.missing.length) relink.open = false
    }
  } catch (e) {
    app.error(e)
  } finally {
    relink.locating = ''
  }
}

async function saveBundle() {
  const before = app.view
  const v = await app.act(api.saveBundleAs)
  const saved = v?.bundle && !v.dirty && (!before?.bundle || before.dirty || v.filePath !== before.filePath) // not cancelled
  if (saved) app.toast('Saved as a bundle: the project and its images are in one file.', 'success')
}

registerCommands(
  { id: 'file.saveBundle', label: 'Save as Bundle…', run: saveBundle, enabled: () => !!app.view?.stickers.length },
  {
    id: 'file.relink', label: 'Relink Missing Images…', run: openRelink,
    // relink.missing is refreshed on open and after relinking; a sticker
    // whose image failed to load may have lost it since.
    enabled: () => relink.missing.length > 0 || !!app.view?.stickers.some((s) => s.status === 'error'),
  },
)

// After opening a project (any change of file), report missing images.
$effect.root(() => {
  let last = ''
  $effect(() => {
    const path = app.view?.filePath ?? ''
    if (path === last) return
    last = path
    if (path) untrack(checkAfterOpen)
  })
})

async function checkAfterOpen() {
  await refreshMissing()
  const n = relink.missing.length
  if (n && !relink.open) {
    app.toast(`${n} image${n === 1 ? '' : 's'} in this project can't be found.`, 'error', { label: 'Relink…', run: openRelink })
  }
}
