<script lang="ts">
  import { formatShortcut, getCommand, runCommand } from '../lib/commands'
  import { debugLog } from '../lib/debuglog.svelte'
  import { app } from '../lib/state.svelte'
  import { UNITS, formatLength } from '../lib/units'
  import Icon from './Icon.svelte'

  let pct = $derived(Math.round(((app.zoom * 72) / 96) * 100))
  let placed = $derived(app.view?.stickers.filter((s) => s.onSheet).length ?? 0)
  let loading = $derived(app.view?.stickers.filter((s) => s.status === 'loading').length ?? 0)
  const settingsTitle = `Settings (${formatShortcut(getCommand('app.settings')?.shortcut)})`
  const consoleTitle = `Debug Console (${formatShortcut(getCommand('view.debugConsole')?.shortcut)})`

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
  <button
    class="settings"
    class:active={app.prefs.debugOpen}
    title={debugLog.unseenErrors ? `${debugLog.unseenErrors} new error(s). ${consoleTitle}` : consoleTitle}
    aria-label="Debug Console"
    onclick={() => runCommand('view.debugConsole')}
  >
    <Icon name="bug" size={13} />
    {#if debugLog.unseenErrors}<span class="badge">{debugLog.unseenErrors > 99 ? '99+' : debugLog.unseenErrors}</span>{/if}
  </button>
  <button class="settings" title={settingsTitle} aria-label="Settings" onclick={() => runCommand('app.settings')}>
    <Icon name="settings" size={13} />
  </button>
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
  .settings {
    width: 24px;
    height: 20px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    border-radius: 4px;
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
  }
  .settings {
    position: relative;
  }
  .settings:hover,
  .settings.active {
    background: var(--bg-hover);
    color: var(--text);
  }
  .badge {
    position: absolute;
    top: -3px;
    right: -5px;
    min-width: 14px;
    height: 14px;
    padding: 0 3px;
    border-radius: 7px;
    background: var(--danger);
    color: #fff;
    font-size: 9px;
    font-weight: 700;
    line-height: 14px;
    text-align: center;
  }
</style>
