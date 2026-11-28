<!-- View › Debug Console: the app log, docked under the canvas. Drag the top
     edge to resize. Filters and height are saved with the other settings. -->
<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte'
  import { LEVELS, SOURCES, debugLog, type LogEntry } from '../lib/debuglog.svelte'
  import { app } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  const MIN_HEIGHT = 90
  const sourceLabels: Record<string, string> = { ui: 'UI', api: 'API', go: 'Go', wails: 'Wails' }

  let list: HTMLDivElement
  let query = $state('')
  let stick = true // follow new entries while scrolled to the bottom
  let copied = $state(false)

  let hidden = $derived(new Set(app.prefs.debugHide))
  let shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return debugLog.entries.filter(
      (e) => !hidden.has(e.level) && !hidden.has(e.source) && (!q || e.msg.toLowerCase().includes(q)),
    )
  })
  let counts = $derived.by(() => {
    const c: Record<string, number> = {}
    for (const e of debugLog.entries) {
      c[e.level] = (c[e.level] ?? 0) + 1
      c[e.source] = (c[e.source] ?? 0) + 1
    }
    return c
  })

  onMount(() => {
    debugLog.visible = true
    debugLog.unseenErrors = 0
    list.scrollTop = list.scrollHeight
  })
  onDestroy(() => (debugLog.visible = false))

  // Keep the newest entry in view unless the user has scrolled up.
  $effect(() => {
    void shown.length
    if (stick) tick().then(() => list && (list.scrollTop = list.scrollHeight))
  })

  function onScroll() {
    stick = list.scrollHeight - list.scrollTop - list.clientHeight < 24
  }

  function toggle(key: string) {
    const h = app.prefs.debugHide
    app.prefs.debugHide = h.includes(key) ? h.filter((k) => k !== key) : [...h, key]
  }

  function resize(e: PointerEvent) {
    e.preventDefault()
    const startY = e.clientY
    const startH = app.prefs.debugHeight
    const max = () => Math.round(window.innerHeight * 0.7)
    const move = (ev: PointerEvent) =>
      (app.prefs.debugHeight = Math.max(MIN_HEIGHT, Math.min(max(), startH - (ev.clientY - startY))))
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }

  const pad = (n: number, w = 2) => String(n).padStart(w, '0')
  function clock(t: number) {
    const d = new Date(t)
    return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`
  }
  const line = (e: LogEntry) => `${clock(e.time)} ${e.level.toUpperCase().padEnd(5)} [${e.source}] ${e.msg}`

  async function copy() {
    try {
      await navigator.clipboard.writeText(shown.map(line).join('\n'))
      copied = true
      setTimeout(() => (copied = false), 1500)
    } catch (e) {
      app.error(e)
    }
  }
</script>

<section class="console" style="height:{app.prefs.debugHeight}px" aria-label="Debug console">
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="grip" onpointerdown={resize} ondblclick={() => (app.prefs.debugHeight = 220)} title="Drag to resize"></div>
  <header>
    <span class="title"><Icon name="bug" size={13} />Debug Console</span>
    <div class="chips" role="group" aria-label="Levels">
      {#each LEVELS as l (l)}
        <button class="chip {l}" class:off={hidden.has(l)} aria-pressed={!hidden.has(l)} onclick={() => toggle(l)}>
          {l}<span class="n">{counts[l] ?? 0}</span>
        </button>
      {/each}
    </div>
    <div class="chips" role="group" aria-label="Sources">
      {#each SOURCES as s (s)}
        <button class="chip" class:off={hidden.has(s)} aria-pressed={!hidden.has(s)} onclick={() => toggle(s)}>
          {sourceLabels[s]}<span class="n">{counts[s] ?? 0}</span>
        </button>
      {/each}
    </div>
    <label class="search">
      <Icon name="search" size={12} />
      <input class="input" placeholder="Filter" bind:value={query} onkeydown={(e) => e.key === 'Escape' && (query = '')} />
    </label>
    <span class="spacer"></span>
    <button class="btn ghost small" onclick={copy} title="Copy the shown entries">
      <Icon name={copied ? 'check' : 'copy'} size={13} />{copied ? 'Copied' : 'Copy'}
    </button>
    <button class="btn ghost small" onclick={() => debugLog.clear()} title="Clear the console">
      <Icon name="eraser" size={13} />Clear
    </button>
    <button class="btn ghost icon" onclick={() => (app.prefs.debugOpen = false)} title="Close (Ctrl+J)" aria-label="Close">
      <Icon name="x" size={14} />
    </button>
  </header>
  <div class="list" bind:this={list} onscroll={onScroll} role="log">
    {#each shown as e (e.id)}
      <div class="row {e.level}">
        <span class="time">{clock(e.time)}</span>
        <span class="level">{e.level}</span>
        <span class="source">{sourceLabels[e.source]}</span>
        <span class="msg">{e.msg}</span>
      </div>
    {:else}
      <p class="empty muted">{debugLog.entries.length ? 'No entries match the filters.' : 'Nothing logged yet.'}</p>
    {/each}
  </div>
</section>

<style>
  .console {
    position: relative;
    display: flex;
    flex-direction: column;
    flex-shrink: 0;
    min-height: 90px;
    background: var(--bg-panel);
    border-top: 1px solid var(--border);
  }
  .grip {
    position: absolute;
    left: 0;
    right: 0;
    top: -3px;
    height: 6px;
    cursor: ns-resize;
    z-index: 1;
  }
  header {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 30px;
    padding: 0 6px 0 10px;
    background: var(--bg-panel-head);
    border-bottom: 1px solid var(--border);
    flex-shrink: 0;
  }
  .title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 600;
    white-space: nowrap;
  }
  .chips {
    display: flex;
    gap: 3px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 20px;
    padding: 0 7px;
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    background: var(--bg-input);
    color: var(--text);
    font-size: 11px;
    text-transform: capitalize;
    cursor: pointer;
  }
  .chip .n {
    color: var(--text-dim);
    font-variant-numeric: tabular-nums;
  }
  .chip.warn {
    color: var(--warning);
  }
  .chip.error {
    color: var(--danger);
  }
  .chip.off {
    opacity: 0.45;
    text-decoration: line-through;
    border-style: dashed;
  }
  .search {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--text-dim);
  }
  .search .input {
    width: 160px;
    height: 22px;
  }
  .spacer {
    flex: 1;
  }
  .list {
    flex: 1;
    overflow: auto;
    padding: 2px 0;
    font: 11.5px/1.45 ui-monospace, 'JetBrains Mono', 'Cascadia Mono', 'DejaVu Sans Mono', Menlo, Consolas, monospace;
    user-select: text;
  }
  .row {
    display: grid;
    grid-template-columns: auto 4.2em 3.6em 1fr;
    gap: 10px;
    padding: 1px 10px;
  }
  .row:hover {
    background: var(--bg-hover);
  }
  .time,
  .source {
    color: var(--text-faint);
  }
  .level {
    text-transform: uppercase;
    color: var(--text-dim);
  }
  .msg {
    white-space: pre-wrap;
    word-break: break-word;
  }
  .row.debug .msg {
    color: var(--text-dim);
  }
  .row.warn {
    background: color-mix(in srgb, var(--warning) 8%, transparent);
  }
  .row.warn .level,
  .row.warn .msg {
    color: var(--warning);
  }
  .row.error {
    background: color-mix(in srgb, var(--danger) 10%, transparent);
  }
  .row.error .level,
  .row.error .msg {
    color: var(--danger);
  }
  .empty {
    margin: 10px;
    font-family: system-ui, sans-serif;
  }
</style>
