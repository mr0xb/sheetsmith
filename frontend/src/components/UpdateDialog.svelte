<!-- Help › Check for Updates…: asks GitHub for the latest release and shows
     whether this build is current, with the new release's notes. -->
<script lang="ts">
  import { BrowserOpenURL } from '../../wailsjs/runtime/runtime'
  import { RELEASES_URL, releaseDate, updates } from '../lib/updates.svelte'
  import Icon from './Icon.svelte'

  let r = $derived(updates.result)
  let released = $derived(r ? releaseDate(r.publishedAt) : '')

  const close = () => (updates.open = false)
  const openRelease = () => BrowserOpenURL(r?.url || RELEASES_URL)
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="Check for updates">
    <header>
      <span>Check for Updates</span>
      <button class="btn ghost icon" onclick={close} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>

    <div class="body" aria-live="polite">
      {#if updates.checking}
        <div class="status">
          <span class="spin"><Icon name="loader" size={22} /></span>
          <div>
            <p class="title">Checking for updates…</p>
            <p class="muted">Asking GitHub for the latest Sheetsmith release.</p>
          </div>
        </div>
      {:else if updates.error}
        <div class="status">
          <span class="danger"><Icon name="circle-x" size={22} /></span>
          <div>
            <p class="title">Couldn't check for updates</p>
            <p class="muted">{updates.error}</p>
          </div>
        </div>
      {:else if r?.available}
        <div class="status">
          <span class="accent"><Icon name="download" size={22} /></span>
          <div>
            <p class="title">Sheetsmith v{r.latest} is available</p>
            <p class="muted">
              You have version {r.current}{#if r.devBuild}&nbsp;(a development build){/if}.{#if released}&nbsp;Released {released}.{/if}
            </p>
          </div>
        </div>
        {#if r.notes}
          <div class="notes">{r.notes}{#if r.truncated}{'\n'}…{/if}</div>
          {#if r.truncated}<p class="muted more">The release page has the full notes.</p>{/if}
        {/if}
      {:else if r}
        <div class="status">
          <span class="success"><Icon name="circle-check" size={22} /></span>
          <div>
            {#if r.ahead}
              <p class="title">No newer release</p>
              <p class="muted">You have version {r.current}, which is newer than the latest release (v{r.latest}).</p>
            {:else}
              <p class="title">Sheetsmith is up to date</p>
              <p class="muted">Version {r.current} is the latest release.</p>
            {/if}
          </div>
        </div>
      {/if}
      <p class="privacy">Sheetsmith only checks when you ask, and sends no personal data.</p>
    </div>

    <footer>
      {#if updates.error}
        <button class="btn ghost" onclick={() => BrowserOpenURL(RELEASES_URL)}><Icon name="external" size={14} />Releases page</button>
      {/if}
      <span class="grow"></span>
      {#if r?.available && !updates.checking}
        <button class="btn" onclick={close}>Later</button>
        <button class="btn primary" onclick={openRelease}><Icon name="external" size={14} />Get v{r.latest}</button>
      {:else}
        {#if !updates.checking}<button class="btn" onclick={() => updates.check()}>{updates.error ? 'Try Again' : 'Check Again'}</button>{/if}
        <button class="btn primary" onclick={close}>Close</button>
      {/if}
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
    width: 440px;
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
  footer {
    border-top: 1px solid var(--border);
  }
  .grow {
    flex: 1;
  }
  .body {
    padding: 16px 14px 12px;
    overflow-y: auto;
    min-height: 0;
  }
  .status {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .status > span {
    display: flex;
    flex: none;
    padding-top: 1px;
  }
  .status p {
    margin: 0;
    line-height: 1.5;
  }
  .title {
    font-size: 13px;
    font-weight: 600;
  }
  .accent {
    color: var(--accent);
  }
  .success {
    color: var(--success);
  }
  .danger {
    color: var(--danger);
  }
  .spin {
    color: var(--text-dim);
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .notes {
    margin: 14px 0 0;
    padding: 10px 12px;
    max-height: 220px;
    overflow-y: auto;
    white-space: pre-wrap;
    line-height: 1.5;
    font-size: 12px;
    color: var(--text-dim);
    background: var(--bg-input);
    border: 1px solid var(--border);
    border-radius: 6px;
    user-select: text;
  }
  .more {
    margin: 6px 0 0;
    font-size: 11px;
  }
  .privacy {
    margin: 14px 0 0;
    font-size: 11px;
    color: var(--text-faint);
  }
</style>
