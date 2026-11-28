// Manual update check (Help › Check for Updates…, and the button in About).
// Go asks GitHub's releases API (update.go, internal/updates); nothing runs
// automatically. The last result is kept here so About and the dialog
// share it.
import { api } from './api'

/** Mirrors updates.Result in internal/updates. */
export interface UpdateResult {
  current: string
  latest: string
  available: boolean
  /** Running a build newer than the latest release. */
  ahead: boolean
  /** Running a pre-release or development build. */
  devBuild: boolean
  name: string
  url: string
  /** Plain-text summary of the release notes. */
  notes: string
  truncated: boolean
  publishedAt: string
}

export const RELEASES_URL = 'https://github.com/mr0xb/sheetsmith/releases'

class UpdateState {
  open = $state(false)
  checking = $state(false)
  result = $state<UpdateResult | null>(null)
  error = $state<string | null>(null)

  /** Opens the dialog and starts a fresh check. */
  show() {
    this.open = true
    void this.check()
  }

  async check() {
    if (this.checking) return
    this.checking = true
    this.error = null
    try {
      this.result = await api.checkForUpdates()
    } catch (e) {
      this.result = null
      this.error = e instanceof Error ? e.message : String(e)
    } finally {
      this.checking = false
    }
  }
}

export const updates = new UpdateState()

/** "Dec 1, 2026", or '' for a missing/zero date. */
export function releaseDate(iso: string): string {
  const d = new Date(iso)
  if (isNaN(+d) || d.getFullYear() < 2000) return ''
  return d.toLocaleDateString(undefined, { dateStyle: 'medium' })
}
