<!-- Custom title bar for the frameless window: app menu, title, window buttons.
     `--wails-draggable: drag` makes empty areas move the window. -->
<script lang="ts">
  import { WindowMinimise, WindowToggleMaximise } from '../../wailsjs/runtime/runtime'
  import { menus, runCommand } from '../lib/commands'
  import { app } from '../lib/state.svelte'
  import logo from '../assets/logo.svg'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  import { recent } from '../lib/recent.svelte'

  let open = $state<number | null>(null)
  let anchors: HTMLButtonElement[] = $state([])

  function toggle(i: number) {
    openSub = ''
    open = open === i ? null : i
  }

  function hover(i: number) {
    if (open !== null && open !== i) {
      openSub = ''
      open = i
    }
  }

  function close() {
    open = null
    openSub = ''
  }

  // File › Open Recent from the keyboard (Mod+Shift+O): open the File menu
  // with the submenu expanded and its first file focused.
  let openSub = $state('')
  let seenRequest = recent.menuRequest
  $effect(() => {
    if (recent.menuRequest === seenRequest) return
    seenRequest = recent.menuRequest
    const i = menus.findIndex((m) => m.items.includes('file.recent'))
    if (i < 0) return
    openSub = 'file.recent'
    open = i
  })
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header class="titlebar" ondblclick={(e) => e.target === e.currentTarget && WindowToggleMaximise()}>
  <button class="brand" title="About Sheetsmith" onclick={() => (app.aboutOpen = true)}>
    <img src={logo} alt="Sheetsmith" draggable="false" />
  </button>
  <nav class="menubar">
    {#each menus as m, i (m.label)}
      <button
        bind:this={anchors[i]}
        class="menu-btn"
        class:open={open === i}
        onclick={() => toggle(i)}
        onpointerenter={() => hover(i)}>{m.label}</button
      >
    {/each}
  </nav>

  <div class="quick">
    <button class="btn ghost icon" title="Undo" disabled={!app.view?.canUndo} onclick={() => runCommand('edit.undo')}>
      <Icon name="undo" size={15} />
    </button>
    <button class="btn ghost icon" title="Redo" disabled={!app.view?.canRedo} onclick={() => runCommand('edit.redo')}>
      <Icon name="redo" size={15} />
    </button>
  </div>

  <div class="title">
    {app.title}{#if app.view?.bundle}<span class="tag">bundle</span>{/if}
  </div>

  <div class="actions">
    <button class="btn small" onclick={() => runCommand('file.import')}><Icon name="import" size={14} />Import</button>
    <button class="btn small" disabled={!app.view?.stickers.length} onclick={() => runCommand('file.export')}>
      <Icon name="download" size={14} />Export
    </button>
    <button class="btn small primary" disabled={!app.view?.stickers.length} onclick={() => runCommand('file.print')}>
      <Icon name="printer" size={14} />Print
    </button>
  </div>

  <div class="window">
    <button class="win" onclick={() => WindowMinimise()} aria-label="Minimize"><Icon name="minus" size={14} /></button>
    <button class="win" onclick={() => WindowToggleMaximise()} aria-label="Maximize"><Icon name="square" size={12} /></button>
    <button class="win close" onclick={() => runCommand('app.quit')} aria-label="Close"><Icon name="x" size={15} /></button>
  </div>
</header>

{#if open !== null && anchors[open]}
  {@const r = anchors[open].getBoundingClientRect()}
  {#key open}
    <Menu items={menus[open].items} x={r.left} y={r.bottom + 2} onclose={close} openSubmenu={openSub} />
  {/key}
{/if}

<style>
  .titlebar {
    --wails-draggable: drag;
    display: flex;
    align-items: center;
    height: 36px;
    padding-left: 8px;
    background: var(--bg-chrome);
    border-bottom: 1px solid var(--border);
    gap: 4px;
  }
  .titlebar button,
  .menubar {
    --wails-draggable: no-drag;
  }
  .brand {
    display: flex;
    align-items: center;
    padding: 0 6px 0 2px;
    border: none;
    background: none;
    cursor: pointer;
  }
  .brand img {
    width: 20px;
    height: 20px;
  }
  .menubar {
    display: flex;
  }
  .menu-btn {
    height: 26px;
    padding: 0 9px;
    border: none;
    border-radius: 4px;
    background: transparent;
    cursor: pointer;
  }
  .menu-btn:hover,
  .menu-btn.open {
    background: var(--bg-hover);
  }
  .quick {
    display: flex;
    margin-left: 6px;
    padding-left: 6px;
    border-left: 1px solid var(--border);
  }
  .title {
    flex: 1;
    text-align: center;
    color: var(--text-dim);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    pointer-events: none;
  }
  .tag {
    margin-left: 6px;
    padding: 0 5px;
    border: 1px solid var(--border-strong);
    border-radius: 3px;
    font-size: 10px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--text-faint);
  }
  .actions {
    display: flex;
    gap: 6px;
    margin-right: 8px;
  }
  .window {
    display: flex;
    align-self: stretch;
  }
  .win {
    width: 44px;
    border: none;
    background: transparent;
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    color: var(--text-dim);
  }
  .win:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .win.close:hover {
    background: var(--close-hover);
    color: #fff;
  }
</style>
