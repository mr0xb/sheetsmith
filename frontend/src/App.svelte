<script lang="ts">
  import { onMount } from 'svelte'
  import Canvas from './components/Canvas.svelte'
  import Dock from './components/Dock.svelte'
  import DebugConsole from './components/DebugConsole.svelte'
  import ExportDialog from './components/ExportDialog.svelte'
  import StatusBar from './components/StatusBar.svelte'
  import TitleBar from './components/TitleBar.svelte'
  import Toasts from './components/Toasts.svelte'
  import Toolbar from './components/Toolbar.svelte'
  import UrlDialog from './components/UrlDialog.svelte'
  import AboutDialog from './components/AboutDialog.svelte'
  import PrintDialog from './components/PrintDialog.svelte'
  import SettingsDialog from './components/SettingsDialog.svelte'
  import MergeDialog from './components/MergeDialog.svelte'
  import { mergeUI } from './lib/merge.svelte'
  import RelinkDialog from './components/RelinkDialog.svelte'
  import { relink } from './lib/projectFiles.svelte'
  import { handleKeydown } from './lib/commands'
  import { app } from './lib/state.svelte'
  import UpdateDialog from './components/UpdateDialog.svelte'
  import { updates } from './lib/updates.svelte'
  import ConfirmDialog from './components/ConfirmDialog.svelte'
  import RecoveryDialog from './components/RecoveryDialog.svelte'
  import { question } from './lib/confirm.svelte'
  import { recovery } from './lib/recovery.svelte'

  onMount(() => {
    app.init()
  })
</script>

<svelte:window
  onkeydown={handleKeydown}
  oncontextmenu={(e) => e.preventDefault()}
  onpaste={(e) => {
    // Paste images/links anywhere except into text fields.
    const t = e.target
    if (!(t instanceof Element && t.closest('input, textarea'))) app.paste(e)
  }}
/>

<div class="shell">
  <TitleBar />
  <div class="main">
    <Toolbar />
    <Canvas />
    {#if app.view}<Dock />{/if}
  </div>
  {#if app.prefs.debugOpen}<DebugConsole />{/if}
  <StatusBar />
</div>

{#if recovery.items.length}<RecoveryDialog />{/if}
{#if question.open}<ConfirmDialog />{/if}

{#if app.exportOpen}<ExportDialog />{/if}
{#if app.printOpen}<PrintDialog />{/if}
{#if app.settingsOpen}<SettingsDialog />{/if}
{#if app.urlOpen}<UrlDialog />{/if}
{#if app.aboutOpen}<AboutDialog />{/if}
{#if updates.open}<UpdateDialog />{/if}
{#if mergeUI.open}<MergeDialog />{/if}
{#if relink.open}<RelinkDialog />{/if}
{#if app.busy}
  <div class="busy"><span class="spinner"></span>{app.busy}</div>
{/if}
<Toasts />

<style>
  .busy {
    position: fixed;
    left: 50%;
    top: 48px;
    transform: translateX(-50%);
    z-index: 1800;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-menu);
    box-shadow: var(--menu-shadow);
  }
  .spinner {
    width: 12px;
    height: 12px;
    border: 2px solid var(--border-strong);
    border-top-color: var(--accent);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .shell {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .main {
    flex: 1;
    display: flex;
    min-height: 0;
  }
</style>
