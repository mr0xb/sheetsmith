<!-- Import an image from a web address. Tip: you can also paste a link
     or an image anywhere in the app with Ctrl+V. -->
<script lang="ts">
  import { app } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let url = $state('')
  let valid = $derived(/^https?:\/\/\S+$/i.test(url.trim()))

  async function go() {
    if (!valid) return
    app.urlOpen = false
    await app.importURL(url.trim())
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (app.urlOpen = false)} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && (app.urlOpen = false)}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="Import from web address">
    <header>
      <span>Import from web address</span>
      <button class="btn ghost icon" onclick={() => (app.urlOpen = false)} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>
    <div class="body">
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" placeholder="https://example.com/sticker.png" bind:value={url} autofocus onkeydown={(e) => e.key === 'Enter' && go()} />
      <p class="muted">Right-click an image in your browser and choose <b>Copy Image Address</b>. You can also paste an image or link straight into the app with Ctrl+V.</p>
    </div>
    <footer>
      <button class="btn" onclick={() => (app.urlOpen = false)}>Cancel</button>
      <button class="btn primary" disabled={!valid} onclick={go}><Icon name="download" size={14} />Import</button>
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
    width: 480px;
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
    justify-content: flex-end;
    border-top: 1px solid var(--border);
  }
  .body {
    padding: 14px;
  }
  .body .input {
    width: 100%;
    height: 28px;
  }
  .body p {
    margin: 10px 0 0;
    line-height: 1.5;
    font-size: 11px;
  }
</style>
