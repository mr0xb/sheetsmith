// In-app log behind the Debug Console (View › Debug Console). It collects:
//   ui    console.* output and uncaught errors in the frontend
//   api   every call to the Go backend, with its duration (errors as errors)
//   go    the backend's own log (internal/applog), backlog + live "log" events
//   wails messages from the Wails framework
// It is installed before anything else runs (main.ts), so startup is covered.
import { EventsOn } from '../../wailsjs/runtime/runtime'

export const LEVELS = ['debug', 'info', 'warn', 'error'] as const
export const SOURCES = ['ui', 'api', 'go', 'wails'] as const
export type LogLevel = (typeof LEVELS)[number]
export type LogSource = (typeof SOURCES)[number]

export interface LogEntry {
  id: number
  time: number // ms since epoch
  level: LogLevel
  source: LogSource
  msg: string
}

/** An entry as sent by Go (internal/applog.Entry). */
interface BackendEntry {
  seq: number
  time: string
  level: string
  source: string
  msg: string
}

const MAX_ENTRIES = 2000
const MAX_ARG_CHARS = 4000

class DebugLog {
  /** Oldest first. Replaced (not mutated) so updates are cheap to track. */
  entries = $state.raw<LogEntry[]>([])
  /** Errors logged while the console was closed (shown on the status bar). */
  unseenErrors = $state(0)
  /** Set by the console while it is open. */
  visible = false

  private nextId = 1
  private pending: LogEntry[] = []
  private flushQueued = false
  private seenSeq = new Set<number>()

  add(level: LogLevel, source: LogSource, msg: string, time = Date.now()) {
    this.pending.push({ id: this.nextId++, time, level, source, msg: msg.trimEnd() })
    if (level === 'error' && !this.visible) this.unseenErrors++
    // Batch bursts (e.g. a slider drag's API calls) into one update.
    if (!this.flushQueued) {
      this.flushQueued = true
      queueMicrotask(() => this.flush())
    }
  }

  clear() {
    this.pending = []
    this.entries = []
    this.unseenErrors = 0
  }

  private flush(sort = false) {
    this.flushQueued = false
    if (!this.pending.length && !sort) return
    let next = this.entries.concat(this.pending)
    this.pending = []
    if (sort) next.sort((a, b) => a.time - b.time || a.id - b.id)
    if (next.length > MAX_ENTRIES) next = next.slice(next.length - MAX_ENTRIES)
    this.entries = next
  }

  private addBackend(e: BackendEntry) {
    if (this.seenSeq.has(e.seq)) return
    this.seenSeq.add(e.seq)
    const level = (LEVELS as readonly string[]).includes(e.level) ? (e.level as LogLevel) : 'info'
    const source = e.source === 'wails' ? 'wails' : 'go'
    this.add(level, source, e.msg, parseGoTime(e.time))
  }

  /** Mirrors console.* and uncaught errors into the log. Call once, first. */
  installConsoleHooks() {
    const map: [keyof Console, LogLevel][] = [['debug', 'debug'], ['log', 'info'], ['info', 'info'], ['warn', 'warn'], ['error', 'error']]
    for (const [method, level] of map) {
      const original = (console[method] as (...a: unknown[]) => void).bind(console)
      ;(console as any)[method] = (...args: unknown[]) => {
        original(...args)
        this.add(level, 'ui', args.map(formatArg).join(' '))
      }
    }
    window.addEventListener('error', (e) => {
      const where = e.filename ? ` (${e.filename.split('/').pop()}:${e.lineno}:${e.colno})` : ''
      this.add('error', 'ui', (e.error?.stack ?? e.message) + where)
    })
    window.addEventListener('unhandledrejection', (e) => this.add('error', 'ui', 'Unhandled rejection: ' + formatArg(e.reason)))
  }

  /** Subscribes to backend log events, then loads the backlog from before. */
  async connectBackend(fetchBacklog: () => Promise<BackendEntry[]>) {
    EventsOn('log', (e: BackendEntry) => this.addBackend(e))
    try {
      for (const e of (await fetchBacklog()) ?? []) this.addBackend(e)
      this.flush(true) // backlog entries are older than live ones: restore time order
    } catch (e) {
      this.add('warn', 'ui', 'Could not load the backend log: ' + formatArg(e))
    }
  }

  /** Wraps a backend call so it is logged with its duration. */
  traceCall<T>(method: string, args: unknown[], run: () => Promise<T>): Promise<T> {
    const t0 = performance.now()
    const label = `${method}(${summarizeArgs(args)})`
    const ms = () => `${Math.round(performance.now() - t0)} ms`
    return run().then(
      (r) => {
        this.add('debug', 'api', `${label} → ${ms()}`)
        return r
      },
      (e) => {
        // Message only: the stack of a backend error is just IPC plumbing.
        this.add('error', 'api', `${label} failed after ${ms()}: ${e instanceof Error ? e.message : formatArg(e)}`)
        throw e
      },
    )
  }
}

export const debugLog = new DebugLog()

/** Go's RFC 3339 times have up to 9 fractional digits; JS dates take 3. */
function parseGoTime(s: string): number {
  const t = Date.parse(s.replace(/(\.\d{3})\d+/, '$1'))
  return Number.isNaN(t) ? Date.now() : t
}

function formatArg(v: unknown): string {
  if (typeof v === 'string') return v
  if (v instanceof Error) {
    // V8 stacks start with "Name: message"; WebKit's are just the frames.
    const head = `${v.name}: ${v.message}`
    if (!v.stack) return head
    return v.stack.includes(v.message) ? v.stack.trimEnd() : `${head}\n${v.stack.trimEnd()}`
  }
  if (v === undefined) return 'undefined'
  try {
    const s = JSON.stringify(v)
    return s.length > MAX_ARG_CHARS ? s.slice(0, MAX_ARG_CHARS) + '…' : s
  } catch {
    return String(v)
  }
}

/** Short, single-line argument list; long strings (e.g. pasted image data) are elided. */
function summarizeArgs(args: unknown[]): string {
  return args
    .map((a) => {
      if (typeof a === 'string') return JSON.stringify(a.length > 60 ? a.slice(0, 57) + '…' : a)
      const s = formatArg(a)
      return s.length > 80 ? s.slice(0, 77) + '…' : s
    })
    .join(', ')
}
