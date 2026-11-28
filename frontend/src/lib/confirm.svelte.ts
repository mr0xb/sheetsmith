// In-app question dialog (themed, keyboard friendly), used to ask before
// replacing a document that has unsaved changes.
import { api } from './api'
import { app } from './state.svelte'

export interface Choice { id: string; label: string; primary?: boolean }

export const question = $state({
  open: false,
  title: '',
  message: '',
  choices: [] as Choice[],
})

let answer: ((id: string) => void) | null = null

/** Shows the dialog; resolves with the chosen ID ('cancel' when dismissed). */
export function ask(title: string, message: string, choices: Choice[]): Promise<string> {
  answer?.('cancel')
  Object.assign(question, { open: true, title, message, choices })
  return new Promise((resolve) => (answer = resolve))
}

export function reply(id: string) {
  question.open = false
  const a = answer
  answer = null
  a?.(id)
}

/**
 * Before replacing the document: if it has unsaved changes, asks whether to
 * save them first. Resolves true when it's fine to go ahead (saved, or the
 * user chose not to save); its autosave is then dropped by the backend.
 */
export async function confirmDiscard(doing: string): Promise<boolean> {
  const v = app.view
  if (!v?.dirty) return true
  const name = v.filePath ? v.filePath.split(/[\\/]/).pop()!.replace(/\.sheetsmith$/, '') : 'Untitled'
  const choice = await ask('Unsaved changes', `Save your changes to “${name}” before ${doing}?`, [
    { id: 'cancel', label: 'Cancel' },
    { id: 'discard', label: 'Don’t Save' },
    { id: 'save', label: v.filePath ? 'Save' : 'Save…', primary: true },
  ])
  if (choice === 'save') {
    const saved = await app.act(api.saveProject)
    return !!saved && !saved.dirty
  }
  return choice === 'discard'
}
