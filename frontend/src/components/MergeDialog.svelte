<!-- Mail merge: one label per row of a CSV/TSV file, from a template text
     with {{placeholders}}. Everything is previewed by Go (same code as the
     merge) while the options change. -->
<script lang="ts">
  import { api } from '../lib/api'
  import { mergeDone, mergeUI, templateOf } from '../lib/merge.svelte'
  import { app } from '../lib/state.svelte'
  import type { MergePreview, MergeRequest, MergeSettings } from '../lib/types'
  import Icon from './Icon.svelte'

  // The template: the selected merge template (or a label's), else the
  // selected text sticker, else a new one made from the columns.
  const sel = app.primary
  const tpl = templateOf(sel) ?? (sel?.text ? sel : null)
  const saved: Partial<MergeSettings> = tpl?.merge ?? {}

  let path = $state(saved.path ?? '')
  let delimiter = $state(saved.delimiter ?? 'auto')
  let header = $state<MergeSettings['header']>(saved.header ?? 'auto')
  let start = $state((saved.startCell ?? 0) + 1)
  let copies = $state(saved.copies ?? 1)
  let imageColumn = $state(saved.imageColumn ?? '')
  let keepEmptyLines = $state(saved.keepEmptyLines ?? false)
  let text = $state<string | null>(tpl?.text?.text ?? null) // null: use the default from the columns
  let preview = $state<MergePreview | null>(null)
  let error = $state('')
  let working = $state(false)
  let area = $state<HTMLTextAreaElement>()

  const delimiters = [
    { value: 'auto', label: 'Detect' },
    { value: ',', label: 'Comma' },
    { value: ';', label: 'Semicolon' },
    { value: '\t', label: 'Tab' },
    { value: '|', label: 'Pipe' },
  ]
  const delimName = (d: string) => delimiters.find((x) => x.value === d)?.label.toLowerCase() ?? JSON.stringify(d)

  function request(): MergeRequest {
    return {
      template: tpl?.id ?? '', text: text ?? undefined, path: path.trim(), delimiter, header,
      startCell: Math.max(0, Math.round(start) - 1), copies: Math.max(1, Math.round(copies)), imageColumn, keepEmptyLines,
    }
  }

  // Re-preview (debounced) whenever anything changes.
  let seq = 0
  $effect(() => {
    const req = request()
    const n = ++seq
    if (!req.path) {
      preview = null
      error = ''
      return
    }
    const timer = setTimeout(async () => {
      try {
        const p = await api.previewMerge(req)
        if (n !== seq) return
        preview = p
        error = ''
        if (text === null) text = p.text
      } catch (e) {
        if (n !== seq) return
        preview = null
        error = e instanceof Error ? e.message : String(e)
      }
    }, 200)
    return () => clearTimeout(timer)
  })

  async function browse() {
    try {
      const p = await api.pickFile('Choose a data file', ['csv', 'tsv', 'txt'])
      if (p) path = p
    } catch {
      app.toast('Type the file path instead (no file dialog here)', 'info')
    }
  }

  function insert(col: string) {
    const tag = `{{${col}}}`
    const t = text ?? ''
    const el = area
    const at = el ? el.selectionStart : t.length
    const end = el ? el.selectionEnd : t.length
    text = t.slice(0, at) + tag + t.slice(end)
    queueMicrotask(() => {
      el?.focus()
      el?.setSelectionRange(at + tag.length, at + tag.length)
    })
  }

  async function run() {
    working = true
    try {
      const res = await api.merge(request())
      mergeDone(res)
      app.select(res.template)
      mergeUI.open = false
    } catch (e) {
      app.error(e)
    } finally {
      working = false
    }
  }

  function close() {
    if (!working) mergeUI.open = false
  }

  let missing = $derived(new Set(preview?.missing ?? []))
  let canMerge = $derived(!!preview && preview.labels > 0 && !working)
  let perPage = $derived(preview?.perPage || app.view?.perPage || 0)
  let base = $derived(app.layoutInfo?.arrange === '' ? '' : 'Mail merge fills cells: switch the layout to a grid or label sheet first.')
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="Mail merge">
    <header>
      <span><Icon name="spreadsheet" size={15} /> Mail merge</span>
      <button class="btn ghost icon" onclick={close} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>

    <div class="body">
      <section>
        <label class="lbl" for="merge-path">Data file (CSV or TSV, e.g. exported from a spreadsheet)</label>
        <div class="row">
          <input id="merge-path" class="input grow" placeholder="/path/to/addresses.csv" bind:value={path} spellcheck="false" />
          <button class="btn" onclick={browse}><Icon name="open" size={14} />Browse…</button>
        </div>
        <div class="row opts">
          <label>Delimiter
            <select class="input" bind:value={delimiter}>
              {#each delimiters as d (d.value)}
                <option value={d.value}>{d.value === 'auto' && preview ? `Detect (${delimName(preview.delimiter)})` : d.label}</option>
              {/each}
            </select>
          </label>
          <label class="check">
            <input type="checkbox" checked={preview?.hasHeader ?? header !== 'no'} onchange={(e) => (header = e.currentTarget.checked ? 'yes' : 'no')} />
            First row has column names{#if header === 'auto' && preview}&nbsp;<span class="muted">(detected)</span>{/if}
          </label>
          {#if preview}<span class="muted small">{preview.rowCount} row{preview.rowCount === 1 ? '' : 's'} · {preview.encoding}</span>{/if}
        </div>
        {#if error}<div class="msg danger"><Icon name="alert" size={14} />{error}</div>{/if}
        {#if preview}
          <div class="table">
            <table>
              <thead>
                <tr>{#each preview.columns as c (c)}<th class:img={c === imageColumn}>{c}</th>{/each}</tr>
              </thead>
              <tbody>
                {#each preview.rows as r, i (i)}
                  <tr>{#each r as cell, j (j)}<td title={cell}>{cell}</td>{/each}</tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </section>

      <section>
        <div class="lbl">
          Label text
          <span class="muted">· {tpl ? `template: “${tpl.name}”` : 'a new text sticker will hold this template'}</span>
        </div>
        <textarea class="input text" rows="5" bind:this={area} value={text ?? ''} oninput={(e) => (text = e.currentTarget.value)} spellcheck="false"
          placeholder={'{{Name}}\n{{Street}}\n{{City}}, {{State}} {{ZIP}}'}></textarea>
        {#if preview}
          <div class="chips">
            <span class="muted small">Insert:</span>
            {#each preview.columns as c (c)}<button class="chip" onclick={() => insert(c)}>{c}</button>{/each}
          </div>
          {#if preview.missing.length}
            <div class="msg danger"><Icon name="alert" size={14} />
              {#each preview.missing as m, i (m)}{i ? ', ' : ''}<code>{`{{${m}}}`}</code>{/each}
              {preview.missing.length === 1 ? ' matches' : ' match'} no column and will be left empty.
            </div>
          {:else if preview.placeholders.length === 0 && !imageColumn}
            <div class="msg warn"><Icon name="alert" size={14} />The text has no {'{{placeholders}}'}, so every label will be the same.</div>
          {/if}
        {/if}
      </section>

      <section class="grid">
        <label>Start at label
          <input class="input" type="number" min="1" bind:value={start} />
          <span class="muted small">{perPage ? `of ${perPage} per sheet; skips labels already used` : ''}</span>
        </label>
        <label>Copies per row
          <input class="input" type="number" min="1" max="1000" bind:value={copies} />
        </label>
        <label>Image column
          <select class="input" bind:value={imageColumn}>
            <option value="">None{tpl?.source ? ' (use the template’s image)' : ''}</option>
            {#each preview?.columns ?? [] as c (c)}<option value={c}>{c}</option>{/each}
          </select>
          <span class="muted small">file names, relative to the data file</span>
        </label>
        <label class="check">
          <input type="checkbox" checked={!keepEmptyLines} onchange={(e) => (keepEmptyLines = !e.currentTarget.checked)} />
          Remove lines left empty
        </label>
      </section>

      {#if preview}
        <section>
          {#if preview.labels > 0}
            <p class="summary">
              <Icon name="circle-check" size={14} />
              Creates <b>{preview.labels}</b> label{preview.labels === 1 ? '' : 's'} in cells {preview.firstCell + 1}–{preview.lastCell + 1}{#if preview.pages > 1}, on {preview.pages} pages{/if}.
            </p>
            {#if preview.samples.length}
              <div class="samples">
                {#each preview.samples as s, i (i)}<pre>{s}</pre>{/each}
              </div>
            {/if}
          {/if}
          {#each preview.warnings as w (w)}<div class="msg warn"><Icon name="alert" size={14} />{w}</div>{/each}
        </section>
      {:else if base}
        <div class="msg warn"><Icon name="alert" size={14} />{base}</div>
      {/if}
    </div>

    <footer>
      <span class="muted small">Labels are regular stickers you can still edit. Update them later from the template's Text panel.</span>
      <span class="spacer"></span>
      <button class="btn" onclick={close} disabled={working}>Cancel</button>
      <button class="btn primary" onclick={run} disabled={!canMerge}>
        {#if working}<Icon name="loader" size={14} class="spin" />{:else}<Icon name="spreadsheet" size={14} />{/if}Merge
      </button>
    </footer>
  </div>
</div>

<style>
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
    width: 720px;
    max-width: calc(100vw - 32px);
    max-height: 90vh;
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
  header span {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  footer {
    border-top: 1px solid var(--border);
  }
  .spacer {
    flex: 1;
  }
  .body {
    padding: 4px 14px 10px;
    overflow-y: auto;
  }
  section {
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
  }
  section:last-child {
    border-bottom: none;
  }
  .lbl {
    display: block;
    margin-bottom: 6px;
    color: var(--text-dim);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .row.opts {
    margin-top: 8px;
    gap: 16px;
  }
  .grow {
    flex: 1;
  }
  label {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text-dim);
  }
  .check {
    color: var(--text);
  }
  .small {
    font-size: 11px;
  }
  .msg {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 8px;
    padding: 6px 8px;
    border-radius: 4px;
    border: 1px solid var(--warning);
    line-height: 1.4;
  }
  .msg.danger {
    border-color: var(--danger);
  }
  .msg :global(svg) {
    color: var(--warning);
  }
  .msg.danger :global(svg) {
    color: var(--danger);
  }
  .table {
    margin-top: 8px;
    max-height: 150px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: 4px;
  }
  table {
    border-collapse: collapse;
    width: 100%;
    font-size: 11px;
  }
  th,
  td {
    max-width: 180px;
    padding: 3px 8px;
    border-bottom: 1px solid var(--border);
    text-align: left;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  th {
    position: sticky;
    top: 0;
    background: var(--bg-panel-head);
    color: var(--text-dim);
    font-weight: 600;
  }
  th.img {
    color: var(--accent);
  }
  .text {
    width: 100%;
    height: auto;
    padding: 6px 8px;
    resize: vertical;
    font-family: inherit;
    line-height: 1.4;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
    margin-top: 6px;
  }
  .chip {
    padding: 2px 8px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-input);
    color: var(--text);
    font-size: 11px;
    cursor: pointer;
  }
  .chip:hover {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  code {
    font-size: 11px;
  }
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px 16px;
  }
  .grid label:not(.check) {
    flex-wrap: wrap;
  }
  .grid input[type='number'] {
    width: 70px;
  }
  .grid select {
    min-width: 140px;
  }
  .summary {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
  }
  .summary :global(svg) {
    color: var(--success);
  }
  .samples {
    display: flex;
    gap: 8px;
    margin-top: 8px;
    overflow-x: auto;
  }
  .samples pre {
    flex: none;
    min-width: 140px;
    max-width: 220px;
    margin: 0;
    padding: 6px 8px;
    border: 1px dashed var(--border-strong);
    border-radius: 4px;
    background: var(--bg-input);
    font: inherit;
    font-size: 11px;
    line-height: 1.4;
    white-space: pre-wrap;
    overflow: hidden;
  }
</style>
