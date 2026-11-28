// Mail merge: the dialog's open state, its commands, and updating labels.
import { api } from './api'
import { registerCommands } from './commands'
import { app } from './state.svelte'
import type { MergeResult, Sticker } from './types'

class MergeUI {
  open = $state(false)
}

export const mergeUI = new MergeUI()

/** The template behind a sticker: itself, or the one a merged label came from. */
export function templateOf(s: Sticker | null): Sticker | null {
  if (!s) return null
  if (s.mergedFrom) return app.view?.stickers.find((x) => x.id === s.mergedFrom!.template) ?? null
  return s.merge ? s : null
}

/** Applies a merge result and reports it. */
export function mergeDone(res: MergeResult, verb = 'Created') {
  app.apply(res.view)
  app.toast(`${verb} ${res.labels} label${res.labels === 1 ? '' : 's'}`, 'success')
  for (const w of res.warnings ?? []) app.toast(w, 'info')
}

/** Regenerates a template's labels after its text or the data changed. */
export async function remerge(id: string) {
  try {
    mergeDone(await api.remerge(id), 'Updated')
  } catch (e) {
    app.error(e)
  }
}

registerCommands(
  { id: 'file.mailMerge', label: 'Mail Merge from CSV…', shortcut: 'Mod+Shift+M', run: () => (mergeUI.open = true), enabled: () => !!app.view },
  {
    id: 'sticker.remerge', label: 'Update Mail Merge Labels', enabled: () => !!templateOf(app.primary),
    run: () => void remerge(templateOf(app.primary)!.id),
  },
)
