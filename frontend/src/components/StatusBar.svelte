<script lang="ts">
  import { app, type Theme } from '../lib/state.svelte'
  import { UNITS, formatLength } from '../lib/units'
  import Icon, { type IconName } from './Icon.svelte'

  let pct = $derived(Math.round(((app.zoom * 72) / 96) * 100))
  let placed = $derived(app.view?.stickers.filter((s) => s.onSheet).length ?? 0)
  let loading = $derived(app.view?.stickers.filter((s) => s.status === 'loading').length ?? 0)
  const themes: { id: Theme; icon: IconName; label: string }[] = [
    { id: 'dark', icon: 'moon', label: 'Dark' },
    { id: 'light', icon: 'sun', label: 'Light' },
    { id: 'system', icon: 'monitor', label: 'System' },
  ]

  function setZoomPct(v: string) {
    const n = parseFloat(v)
    if (n > 0) app.setZoom(((n / 100) * 96) / 72)
  }
</script>

<footer class="status">
  <label class="zoom" title="Zoom (100% = actual size on a 96-DPI screen)">
    <input class="input" value={pct + '%'} onchange={(e) => setZoomPct(e.currentTarget.value)} />
  </label>
  {#if app.view}
    <span>{formatLength(app.view.pageW, app.unit)} × {formatLength(app.view.pageH, app.unit)}</span>
    <span class="sep"></span>
    <span>{placed} / {app.view.cells.length} cells filled</span>
    {#if loading}<span class="sep"></span><span class="loading"><Icon name="loader" size={12} class="spin" /> Loading {loading}…</span>{/if}
  {/if}
  <span class="spacer"></span>
  <select class="input unit" bind:value={app.prefs.unit} title="Measurement units">
    {#each UNITS as u (u.id)}<option value={u.id}>{u.label}</option>{/each}
  </select>
  <div class="themes">
    {#each themes as t (t.id)}
      <button class:active={app.prefs.theme === t.id} title="{t.label} theme" onclick={() => (app.prefs.theme = t.id)}>
        <Icon name={t.icon} size={13} />
      </button>
    {/each}
  </div>
</footer>

<style>
  .status {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 26px;
    padding: 0 8px;
    background: var(--bg-chrome);
    border-top: 1px solid var(--border);
    color: var(--text-dim);
    font-size: 11px;
  }
  .zoom .input {
    width: 56px;
    height: 20px;
    text-align: center;
  }
  .sep {
    width: 1px;
    height: 12px;
    background: var(--border);
  }
  .spacer {
    flex: 1;
  }
  .loading {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .unit {
    height: 22px;
    line-height: 20px;
    padding-left: 6px;
    padding-right: 22px;
    background-position: right 7px center;
    font-size: 11px;
  }
  .themes {
    display: flex;
    border: 1px solid var(--border);
    border-radius: 4px;
    overflow: hidden;
  }
  .themes button {
    width: 26px;
    height: 20px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
  }
  .themes button.active {
    background: var(--bg-active);
    color: var(--text);
  }
</style>
