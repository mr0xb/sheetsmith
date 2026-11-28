<!-- Right-hand panel dock with tabs and a resizable width. -->
<script lang="ts">
  import { bottomPanel as Bottom, panels, tabs } from '../lib/panels'
  import { app } from '../lib/state.svelte'
  import { textUI } from '../lib/text.svelte'
  import Icon from './Icon.svelte'

  let tab = $state<'sticker' | 'sheet'>('sheet')
  let userPicked = false

  // Jump to the Sticker tab when something gets selected (until the user picks a tab).
  $effect(() => {
    if (app.primary && !userPicked) tab = 'sticker'
    if (!app.primary) {
      tab = 'sheet'
      userPicked = false
    }
  })

  // Editing text (double-click a text sticker) needs the Sticker tab.
  $effect(() => {
    if (textUI.focusRequest) tab = 'sticker'
  })

  // The Stickers list takes a share of the dock's height (not a fixed size),
  // so both areas grow and shrink with the window. The divider sets the share.
  const MIN_TOP = 160
  const MIN_BOTTOM = 90
  let bodyH = $state(0)
  let layersCollapsed = $derived(!!app.prefs.collapsed['layers'])
  let bottomH = $derived(
    Math.round(Math.max(MIN_BOTTOM, Math.min(bodyH - MIN_TOP, bodyH * app.prefs.layersRatio))),
  )

  function startSplit(e: PointerEvent) {
    e.preventDefault()
    const sy = e.clientY
    const h0 = bottomH
    const move = (ev: PointerEvent) => {
      const h = Math.max(MIN_BOTTOM, Math.min(bodyH - MIN_TOP, h0 - (ev.clientY - sy)))
      app.prefs.layersRatio = bodyH > 0 ? h / bodyH : 0.28
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }

  let visible = $derived(panels.filter((p) => p.tab === tab && (p.when?.() ?? true)))

  function resize(e: PointerEvent) {
    const sx = e.clientX
    const sw = app.prefs.dockWidth
    const move = (ev: PointerEvent) => (app.prefs.dockWidth = Math.min(560, Math.max(260, sw - (ev.clientX - sx))))
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }
</script>

<aside class="dock" style="width:{app.prefs.dockWidth}px">
  <div class="grip" onpointerdown={resize} role="separator" aria-orientation="vertical"></div>
  <nav class="tabs">
    {#each tabs as t (t.id)}
      <button
        class:active={tab === t.id}
        onclick={() => {
          tab = t.id
          userPicked = true
        }}
      >
        {t.label}
        {#if t.id === 'sticker' && app.selection.length > 1}<span class="badge">{app.selection.length}</span>{/if}
      </button>
    {/each}
  </nav>
  <div class="body" bind:clientHeight={bodyH}>
    <div class="top">
      {#each visible as p (p.id)}
        <p.component />
      {:else}
        <div class="empty">
          <Icon name="sticker" size={28} />
          <p>Select a sticker on the sheet to edit its placement and adjustments.</p>
        </div>
      {/each}
    </div>
    {#if !layersCollapsed}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class="split"
        title="Drag to resize · double-click to reset"
        onpointerdown={startSplit}
        ondblclick={() => (app.prefs.layersRatio = 0.28)}
      ></div>
    {/if}
    <div class="bottom" style={layersCollapsed ? '' : `height:${bottomH}px`}><Bottom /></div>
  </div>
</aside>

<style>
  .dock {
    position: relative;
    display: flex;
    flex-direction: column;
    background: var(--bg-panel);
    border-left: 1px solid var(--border);
    min-height: 0;
  }
  .grip {
    position: absolute;
    left: -3px;
    top: 0;
    bottom: 0;
    width: 6px;
    cursor: col-resize;
    z-index: 5;
  }
  .tabs {
    display: flex;
    height: 30px;
    background: var(--bg-chrome);
    border-bottom: 1px solid var(--border);
  }
  .tabs button {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 14px;
    border: none;
    border-right: 1px solid var(--border);
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
  }
  .tabs button.active {
    background: var(--bg-panel);
    color: var(--text);
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .badge {
    padding: 0 5px;
    border-radius: 8px;
    background: var(--accent);
    color: var(--accent-text);
    font-size: 10px;
  }
  .body {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .top {
    flex: 1 1 0;
    overflow-y: auto;
    min-height: 0;
  }
  .split {
    flex: none;
    height: 5px;
    margin: -2px 0;
    position: relative;
    z-index: 2;
    cursor: row-resize;
    border-top: 1px solid var(--border-strong);
    background-clip: content-box;
  }
  .split:hover {
    background: var(--accent);
  }
  .bottom {
    flex: none;
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
  }
  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 40px 24px;
    text-align: center;
    color: var(--text-faint);
  }
</style>
