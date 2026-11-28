// Crash recovery: on startup, offers to restore unsaved work autosaved by a
// session that didn't quit normally (internal/autosave, app_autosave.go).
import { api } from './api'
import { app } from './state.svelte'

/** Mirrors autosave.Recoverable in Go. */
export interface Recoverable { id: string; savedAt: string; filePath: string; name: string; stickers: number }

export const recovery = $state({
  /** Waiting to be restored or discarded; the dialog shows the first. */
  items: [] as Recoverable[],
  busy: false,
})

// Ask once, as soon as the backend is up.
$effect.root(() => {
  let asked = false
  $effect(() => {
    if (!app.view || asked) return
    asked = true
    api.recoverableAutosaves().then(
      (list) => (recovery.items = list ?? []),
      (e) => console.warn('autosave:', e),
    )
  })
})

/** Opens the newest recovered document; any others are offered next time. */
export async function restore(item: Recoverable) {
  recovery.busy = true
  try {
    app.apply(await api.restoreAutosave(item.id))
    app.selection = []
    app.primaryId = null
    app.fitRequest++
    recovery.items = []
    app.toast(`Restored your unsaved changes to ${item.name}. Save to keep them.`, 'success')
  } catch (e) {
    app.error(e)
    recovery.items = recovery.items.filter((i) => i.id !== item.id)
  } finally {
    recovery.busy = false
  }
}

export async function discard(item: Recoverable) {
  recovery.busy = true
  try {
    await api.discardAutosave(item.id)
  } catch (e) {
    app.error(e)
  } finally {
    recovery.items = recovery.items.filter((i) => i.id !== item.id)
    recovery.busy = false
  }
}

/** Closes the dialog without deciding; the work is offered again next start. */
export function later() {
  recovery.items = []
}

/** "today at 10:42", "yesterday at 18:05" or a date, plus how long ago. */
export function when(iso: string): string {
  const d = new Date(iso)
  const now = new Date()
  const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
  const at =
    d.getTime() >= day ? `today at ${time}` : d.getTime() >= day - 864e5 ? `yesterday at ${time}` : `${d.toLocaleDateString()} at ${time}`
  const mins = Math.round((now.getTime() - d.getTime()) / 6e4)
  const ago = mins < 1 ? 'just now' : mins < 60 ? `${mins} min ago` : mins < 48 * 60 ? `${Math.round(mins / 60)} h ago` : ''
  return ago ? `${at} (${ago})` : at
}
