<!-- Export / print dialog. Exporters and their options come from Go. -->
<script lang="ts">
  import { api } from '../lib/api'
  import ParamForm from '../lib/controls/ParamForm.svelte'
  import { app } from '../lib/state.svelte'
  import type { Values } from '../lib/types'
  import Icon from './Icon.svelte'

  let exporters = $derived(app.caps?.exporters ?? [])
  let id = $state(app.prefs.lastExporter)
  let ex = $derived(exporters.find((e) => e.id === id) ?? exporters[0])
  let values = $derived<Values>({
    ...Object.fromEntries((ex?.params ?? []).map((p) => [p.key, p.default])),
    ...(app.prefs.exportValues[ex?.id ?? ''] ?? {}),
  })
  let working = $state<'export' | 'print' | null>(null)
  let placed = $derived(app.view?.stickers.filter((s) => s.onSheet).length ?? 0)

  function set(v: Values) {
    if (ex) app.prefs.exportValues[ex.id] = v
  }

  function choose(newId: string) {
    id = newId
    app.prefs.lastExporter = newId
  }

  async function run(kind: 'export' | 'print') {
    if (!ex) return
    working = kind
    app.progress = null
    try {
      const v = $state.snapshot(values)
      const res = kind === 'print' ? await api.print(v) : await api.export(ex.id, v)
      for (const w of res.warnings ?? []) app.toast(w, 'error')
      const paths = res.paths ?? []
      if (kind === 'print') {
        app.toast('Opened the print PDF. In the print dialog choose "Actual size" / 100% scale.', 'success')
        close()
      } else if (paths.length) {
        const name = paths[0].split(/[\\/]/).pop()
        const msg = paths.length > 1 ? `Exported ${paths.length} files (${name}, …)` : `Exported ${name}`
        app.toast(msg, 'success', { label: 'Show', run: () => api.showInFolder(paths[0]) })
        close()
      }
    } catch (e) {
      app.error(e)
    } finally {
      working = null
      app.progress = null
    }
  }

  function close() {
    if (!working) app.exportOpen = false
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="Export">
    <header>
      <span>Export / Print</span>
      <button class="btn ghost icon" onclick={close} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>
    <div class="content">
      <div class="formats">
        {#each exporters as e (e.id)}
          <button class:active={ex?.id === e.id} onclick={() => choose(e.id)}>
            <b>.{e.extension}</b><span>{e.name}</span>
          </button>
        {/each}
      </div>
      <div class="options">
        {#if ex}<ParamForm specs={ex.params} {values} onchange={set} />{/if}
        <p class="muted note">
          {placed} sticker(s) on {app.view?.pages ?? 1} page(s).
          {#if (app.view?.pages ?? 1) > 1 && ex && !ex.multiPage}Each page is saved as its own file.{/if}
          Every sticker is re-rendered from its original image at full quality.
        </p>
      </div>
    </div>
    {#if working && app.progress}
      <div class="progress"><div style="width:{(app.progress.done / app.progress.total) * 100}%"></div></div>
    {/if}
    <footer>
      <button class="btn" onclick={close} disabled={!!working}>Cancel</button>
      <span class="spacer"></span>
      {#if ex?.id === 'pdf'}
        <button class="btn" onclick={() => run('print')} disabled={!!working || !placed}>
          {#if working === 'print'}<Icon name="loader" size={14} class="spin" />{:else}<Icon name="printer" size={14} />{/if}Print…
        </button>
      {/if}
      <button class="btn primary" onclick={() => run('export')} disabled={!!working || !placed}>
        {#if working === 'export'}<Icon name="loader" size={14} class="spin" />{:else}<Icon name="download" size={14} />{/if}Export…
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
    width: 620px;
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
  .formats {
    width: 200px;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    border-right: 1px solid var(--border);
  }
  .formats button {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg-input);
    text-align: left;
    cursor: pointer;
  }
  .formats button span {
    color: var(--text-dim);
    font-size: 11px;
  }
  .formats button.active {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .options {
    flex: 1;
    padding: 14px;
    overflow-y: auto;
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
