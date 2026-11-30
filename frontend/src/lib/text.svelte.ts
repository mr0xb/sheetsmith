// Text stickers: the Add Text command, the font list, and the request to
// focus the Text panel's text field (double-click on a text sticker).
import { api } from './api'
import { registerCommands } from './commands'
import { app } from './state.svelte'
import type { TextOptions } from './types'

class TextUI {
  /** Style specs and font families, loaded once. */
  options = $state<TextOptions | null>(null)
  /** Set to ask the Text panel to focus (and select) its text field. */
  wantFocus = $state(false)
  /** Incremented with wantFocus so the dock can switch to the Sticker tab. */
  focusRequest = $state(0)
  private loading: Promise<void> | null = null

  load() {
    this.loading ??= api
      .textOptions()
      .then((o) => void (this.options = o))
      .catch((e) => {
        this.loading = null
        app.error(e)
      })
    return this.loading
  }

  focus() {
    app.prefs.collapsed['text'] = false
    this.wantFocus = true
    this.focusRequest++
  }
}

export const textUI = new TextUI()

/** Adds a text sticker on the current page: after the selected sticker when it's
 *  there, else in the page's first empty cell. */
export async function addText() {
  const p = app.primary
  const start = p?.onSheet && app.view?.arrange === '' ? p.cell + 1 : -1
  try {
    const res = await api.addText(start, app.activePage)
    app.apply(res.view)
    for (const s of res.skipped ?? []) app.toast(s, 'error')
    if (res.added?.length) {
      app.select(res.added[0])
      textUI.focus()
    }
  } catch (e) {
    app.error(e)
  }
}

registerCommands(
  { id: 'sticker.addText', label: 'Add Text', shortcut: 'T', run: () => void addText(), enabled: () => !!app.view },
  { id: 'sticker.editText', label: 'Edit Text', run: () => textUI.focus(), enabled: () => !!app.primary?.text },
)
