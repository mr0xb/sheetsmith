<!-- File › Print: sends the sheet straight to a printer (CUPS on Linux and
     macOS) at 100% scale, or opens it as a PDF in the system viewer. The
     options (the PDF exporter's) are remembered per printer in printers.json,
     including each printer's alignment offsets (see AlignmentPanel). -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { api } from '../lib/api'
  import { openCricutExport } from '../lib/cricut.svelte'
  import ParamForm from '../lib/controls/ParamForm.svelte'
  import { printAlign } from '../lib/printAlign.svelte'
  import { app } from '../lib/state.svelte'
  import type { Printer, PrintSettings, Values } from '../lib/types'
  import { formatLength } from '../lib/units'
  import AlignmentPanel from './AlignmentPanel.svelte'
  import Icon from './Icon.svelte'
  import LowResNotice from './LowResNotice.svelte'

  const ALIGN_GROUP = 'Printer alignment'
  let printers = $state<Printer[] | null>(null) // null while loading
  let listError = $state('')
  let printer = $state('')
  let pdf = $derived(app.caps?.exporters.find((e) => e.id === 'pdf'))
  let mainSpecs = $derived(pdf?.params.filter((p) => p.group !== ALIGN_GROUP) ?? [])
  let alignSpecs = $derived(pdf?.params.filter((p) => p.group === ALIGN_GROUP) ?? [])
  /** null while loading. Printer '' (no printers) uses the defaults. */
  let settings = $state<PrintSettings | null>(null)
  let values = $derived<Values>({
    ...Object.fromEntries((pdf?.params ?? []).map((p) => [p.key, p.default])),
    ...((printer && settings?.printers?.[printer]) || settings?.default || {}),
  })
  let ownSettings = $derived(!!printer && !!settings?.printers?.[printer])
  let alignOpen = $state(false)
  let copies = $state(1)
  let working = $state<'print' | 'viewer' | null>(null)
  let placed = $derived(app.view?.stickers.filter((s) => s.onSheet).length ?? 0)
  let pageName = $derived(app.caps?.pages.find((p) => p.id === app.view?.page.sizeId)?.name)
  let paper = $derived(
    pageName ?? (app.view ? `${formatLength(app.view.pageW, app.unit)} × ${formatLength(app.view.pageH, app.unit)}` : 'the page size'),
  )
  let canPrint = $derived(!working && placed > 0 && !!printer)

  onMount(async () => {
    alignOpen = printAlign.open // File › Printer Alignment Test Page…
    printAlign.open = false
    api
      .printSettings()
      .then((s) => (settings = s))
      .catch((e) => {
        settings = { default: app.prefs.printValues, printers: {} }
        app.error(e)
      })
    try {
      const list = await api.printers()
      printers = list
      const pick = list.find((p) => p.name === app.prefs.lastPrinter) ?? list.find((p) => p.default) ?? list[0]
      printer = pick?.name ?? ''
    } catch (e) {
      printers = []
      listError = e instanceof Error ? e.message : String(e)
    }
  })

  const label = (name: string) => name.replaceAll('_', ' ')

  function choose(name: string) {
    void flushSave() // the previous printer's pending change
    printer = name
    app.prefs.lastPrinter = name
  }

  // Option changes are saved for the selected printer shortly after the
  // last edit (sliders send many), and right away on close or printer change.
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let pendingSave: [string, Values] | null = null

  function store(v: Values) {
    if (!settings) return
    if (printer) settings.printers = { ...(settings.printers ?? {}), [printer]: v }
    else settings.default = v
  }

  function setValues(v: Values) {
    store(v)
    pendingSave = [printer, $state.snapshot(v)]
    clearTimeout(saveTimer)
    saveTimer = setTimeout(flushSave, 300)
  }

  async function flushSave() {
    clearTimeout(saveTimer)
    const p = pendingSave
    pendingSave = null
    if (!p) return
    try {
      await api.savePrintSettings(p[0], p[1])
    } catch (e) {
      app.error(e)
    }
  }

  /** The alignment panel saved corrected options (Go already wrote them). */
  function aligned(v: Values) {
    if (pendingSave?.[0] === printer) pendingSave = null // superseded: the correction includes those edits
    store(v)
  }

  onDestroy(() => void flushSave())

  async function run(kind: 'print' | 'viewer') {
    working = kind
    app.progress = null
    try {
      const v = $state.snapshot(values)
      if (kind === 'print') {
        const n = Math.max(1, Math.min(99, Math.round(copies) || 1))
        const res = await api.printTo(printer, n, v)
        for (const w of res.warnings ?? []) app.toast(w, 'error')
        app.toast(`Sent to ${label(printer)}${res.job ? ` (job ${res.job})` : ''}`, 'success')
      } else {
        const res = await api.print(v)
        for (const w of res.warnings ?? []) app.toast(w, 'error')
        app.toast('Opened the PDF. In the print dialog choose "Actual size" / 100% scale.', 'success')
      }
      working = null
      close()
    } catch (e) {
      app.error(e)
    } finally {
      working = null
      app.progress = null
    }
  }

  function close() {
    if (working) return
    void flushSave()
    app.printOpen = false
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="Print">
    <header>
      <span>Print</span>
      <button class="btn ghost icon" onclick={close} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>
    <div class="content">
      <div class="printers">
        <div class="heading">Printer</div>
        {#if printers === null}
          <p class="muted"><Icon name="loader" size={13} class="spin" /> Looking for printers…</p>
        {:else if printers.length}
          {#each printers as p (p.name)}
            <button class:active={printer === p.name} onclick={() => choose(p.name)} title={p.name}>
              <Icon name="printer" size={14} />
              <span class="name">{label(p.name)}</span>
              {#if p.default}<span class="tag">Default</span>{/if}
            </button>
          {/each}
          <label class="copies">
            <span>Copies</span>
            <input class="input" type="number" min="1" max="99" bind:value={copies} />
          </label>
        {:else}
          <p class="muted empty">
            {#if listError}{listError}{:else if app.caps?.platform === 'windows'}Direct printing isn't available on
              Windows yet.{:else}No printers found.{/if}
            Use <b>Open in PDF Viewer</b> and print from there.
          </p>
        {/if}
      </div>
      <div class="options">
        {#if pdf && settings && printers !== null}
          <div class="for">
            {#if printer}
              Options for <b title={printer}>{label(printer)}</b>
              <span class="muted">{ownSettings ? '· saved for this printer' : '· not changed for this printer yet'}</span>
            {:else}
              Options
            {/if}
          </div>
          <ParamForm specs={mainSpecs} {values} onchange={setValues} />
          <div class="align">
            <ParamForm specs={alignSpecs} {values} onchange={setValues} />
            <AlignmentPanel {printer} {values} {paper} direct={!!printers.length} bind:expanded={alignOpen} onapplied={aligned} />
          </div>
        {:else}
          <p class="muted"><Icon name="loader" size={13} class="spin" /> Loading options…</p>
        {/if}
        <LowResNotice />
        <div class="cricut">
          <span>
            <b>Cutting with a Cricut?</b> A Cricut only cuts sheets that Cricut Design Space prints, with its own marks.
            Export a Print Then Cut image instead, and print it from Design Space.
          </span>
          <button class="btn" onclick={openCricutExport}>Export for Cricut…</button>
        </div>
        <p class="muted note">
          {placed} sticker(s) on {app.view?.pages ?? 1} page(s), printed at 100% scale on
          {paper}
          paper. Load matching paper in the printer.
        </p>
      </div>
    </div>
    {#if working && app.progress}
      <div class="progress"><div style="width:{(app.progress.done / app.progress.total) * 100}%"></div></div>
    {/if}
    <footer>
      <button class="btn" onclick={close} disabled={!!working}>Cancel</button>
      <span class="spacer"></span>
      <button
        class="btn"
        class:primary={printers?.length === 0}
        onclick={() => run('viewer')}
        disabled={!!working || !placed}
        title="Open the sheet as a PDF and print it from your PDF viewer"
      >
        {#if working === 'viewer'}<Icon name="loader" size={14} class="spin" />{:else}<Icon name="external" size={14} />{/if}Open in PDF Viewer
      </button>
      {#if printers?.length}
        <button class="btn primary" onclick={() => run('print')} disabled={!canPrint}>
          {#if working === 'print'}<Icon name="loader" size={14} class="spin" />{:else}<Icon name="printer" size={14} />{/if}Print
        </button>
      {/if}
    </footer>
  </div>
</div>

<style>
  .cricut {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 12px 0 0;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg-input);
    font-size: 11px;
    line-height: 1.5;
    color: var(--text-dim);
  }
  .cricut b {
    color: var(--text);
  }
  .cricut .btn {
    flex: none;
  }
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 1500;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.45);
  }
  .dialog {
    width: 660px;
    max-height: 86vh;
    display: flex;
    flex-direction: column;
    background: var(--bg-panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    box-shadow: var(--menu-shadow);
  }
  header,
  footer {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px 8px 14px;
  }
  header {
    justify-content: space-between;
    font-weight: 600;
    border-bottom: 1px solid var(--border);
  }
  footer {
    border-top: 1px solid var(--border);
  }
  .spacer {
    flex: 1;
  }
  .content {
    display: flex;
    min-height: 0;
    overflow: hidden;
  }
  .printers {
    width: 230px;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    border-right: 1px solid var(--border);
    overflow-y: auto;
  }
  .heading {
    color: var(--text-dim);
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    margin-bottom: 2px;
  }
  .printers button {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg-input);
    text-align: left;
    cursor: pointer;
  }
  .printers button.active {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tag {
    font-size: 10px;
    color: var(--text-dim);
    border: 1px solid var(--border-strong);
    border-radius: 3px;
    padding: 0 4px;
  }
  .copies {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-top: 8px;
  }
  .copies .input {
    width: 64px;
  }
  .empty {
    margin: 4px 0;
    line-height: 1.5;
    font-size: 12px;
  }
  .options {
    flex: 1;
    padding: 14px;
    overflow-y: auto;
  }
  .for {
    margin-bottom: 10px;
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .align {
    margin-top: 8px;
  }
  .note {
    margin: 14px 0 0;
    font-size: 11px;
    line-height: 1.5;
  }
  .progress {
    height: 3px;
    background: var(--border);
  }
  .progress div {
    height: 100%;
    background: var(--accent);
    transition: width 0.15s;
  }
</style>
