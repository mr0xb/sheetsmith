<!-- Settings › Appearance & Behavior › Appearance: the color theme. -->
<script lang="ts">
  import { api } from '../../lib/api'
  import { app } from '../../lib/state.svelte'
  import { SYSTEM_THEME, themes } from '../../lib/themes.svelte'
  import Icon from '../Icon.svelte'

  const choices = $derived([
    { id: SYSTEM_THEME, name: 'System', note: 'Dark or Light, following your desktop' },
    ...themes.list,
  ])

  async function openThemesFolder() {
    try {
      await api.openThemesFolder()
    } catch (e) {
      app.error(e)
    }
  }
</script>

{#snippet mini(theme: string)}
  <div class="mini" data-theme={theme}>
    <div class="m-bar"><i></i><i></i><i></i><span class="m-btn"></span></div>
    <div class="m-body">
      <div class="m-canvas"><div class="m-page"><span></span><span class="sel"></span></div></div>
      <div class="m-dock"><b></b><b class="dim"></b><b class="dim"></b><span class="m-slider"></span></div>
    </div>
  </div>
{/snippet}

<h3>Theme</h3>
<div class="themes" role="radiogroup" aria-label="Theme">
  {#each choices as t (t.id)}
    <button
      class="theme"
      class:active={app.prefs.theme === t.id}
      role="radio"
      aria-checked={app.prefs.theme === t.id}
      onclick={() => (app.prefs.theme = t.id)}
    >
      <div class="preview">
        {#if t.id === SYSTEM_THEME}
          {@render mini('dark')}
          <div class="half">{@render mini('light')}</div>
        {:else}
          {@render mini(t.id)}
        {/if}
      </div>
      <span class="label">
        {#if app.prefs.theme === t.id}<Icon name="check" size={13} />{/if}{t.name}
      </span>
      {#if t.note}<span class="note">{t.note}</span>{/if}
    </button>
  {/each}
</div>
<div class="row theme-actions">
  <span class="muted hint" title={themes.dir}>
    Themes are JSON files in the themes folder. Edit one or add your own, then reload.
  </span>
  <button class="btn" onclick={openThemesFolder}><Icon name="open" size={14} />Open Folder</button>
  <button class="btn" onclick={() => app.loadThemes(true)}><Icon name="rotate-ccw" size={14} />Reload</button>
</div>

<style>
  h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 600;
  }
  .themes {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
    padding-bottom: 6px;
  }
  .theme {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 3px;
    padding: 6px 6px 8px;
    border: 1px solid var(--border);
    border-radius: 7px;
    background: var(--bg-input);
    text-align: left;
    cursor: pointer;
  }
  .theme:hover {
    border-color: var(--border-strong);
  }
  .theme.active {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .label {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 4px;
    padding: 0 2px;
    font-weight: 600;
  }
  .note {
    padding: 0 2px;
    font-size: 10.5px;
    color: var(--text-faint);
  }
  .preview {
    position: relative;
    width: 100%;
    aspect-ratio: 16 / 10;
    border-radius: 4px;
    overflow: hidden;
    border: 1px solid var(--border);
  }
  .half {
    position: absolute;
    inset: 0;
    clip-path: polygon(0 0, 100% 0, 0 100%);
  }

  /* Miniature app window, drawn with the theme's own tokens. */
  .mini {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg-app);
  }
  .m-bar {
    display: flex;
    align-items: center;
    gap: 3px;
    height: 14%;
    padding: 0 5px;
    background: var(--bg-chrome);
    border-bottom: 1px solid var(--border);
  }
  .m-bar i {
    width: 12%;
    height: 30%;
    border-radius: 1px;
    background: var(--text-faint);
  }
  .m-btn {
    margin-left: auto;
    width: 16%;
    height: 50%;
    border-radius: 2px;
    background: var(--accent);
  }
  .m-body {
    flex: 1;
    display: flex;
    min-height: 0;
  }
  .m-canvas {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    background: var(--bg-pasteboard);
  }
  .m-page {
    position: relative;
    height: 78%;
    aspect-ratio: 8.5 / 11;
    background: #fff;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.4);
  }
  .m-page span {
    position: absolute;
    left: 14%;
    top: 12%;
    width: 32%;
    height: 24%;
    border-radius: 2px;
    background: var(--cell-line);
  }
  .m-page span.sel {
    left: 54%;
    background: transparent;
    outline: 1.5px solid var(--accent);
  }
  .m-dock {
    width: 34%;
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 6px 5px;
    background: var(--bg-panel);
    border-left: 1px solid var(--border);
  }
  .m-dock b {
    height: 4px;
    width: 80%;
    border-radius: 2px;
    background: var(--text);
  }
  .m-dock b.dim {
    width: 60%;
    background: var(--text-dim);
  }
  .m-slider {
    margin-top: auto;
    height: 3px;
    border-radius: 2px;
    background: linear-gradient(to right, var(--accent) 55%, var(--slider-track) 55%);
  }

  .row {
    display: flex;
    align-items: center;
    padding-bottom: 4px;
  }
  .row .hint {
    flex: 1;
    font-size: 11px;
    line-height: 1.5;
  }
  .row.theme-actions {
    gap: 8px;
    padding: 4px 0 8px;
  }
</style>
