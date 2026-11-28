<!-- Offers to restore unsaved work from a session that didn't quit normally. -->
<script lang="ts">
  import { discard, later, recovery, restore, when } from '../lib/recovery.svelte'
  import Icon from './Icon.svelte'

  const item = $derived(recovery.items[0])
  const more = $derived(recovery.items.length - 1)
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && later()} />

{#if item}
  <div class="backdrop">
    <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="recovery-title">
      <header>
        <Icon name="alert" size={16} />
        <span id="recovery-title">Restore unsaved work?</span>
      </header>
      <div class="body">
        <p>Sheetsmith didn’t close properly. Your unsaved changes were saved automatically:</p>
        <div class="card">
          <div class="name">{item.name}</div>
          <div class="meta">Saved {when(item.savedAt)} · {item.stickers} sticker{item.stickers === 1 ? '' : 's'}</div>
          <div class="path" title={item.filePath}>{item.filePath || 'Never saved to a file'}</div>
        </div>
        <p class="muted">
          Restore opens it as an unsaved sheet{item.filePath ? ' with the same file name' : ''}; save it to keep it. Discard deletes it.
        </p>
        {#if more > 0}
          <p class="muted">
            {more} more unsaved sheet{more === 1 ? ' is' : 's are'} waiting. Discarding this one shows the next; after restoring, the
            rest are offered again the next time Sheetsmith starts.
          </p>
        {/if}
      </div>
      <footer>
        <button class="btn" disabled={recovery.busy} onclick={() => discard(item)}><Icon name="trash" size={14} />Discard</button>
        <!-- svelte-ignore a11y_autofocus -->
        <button class="btn primary" disabled={recovery.busy} onclick={() => restore(item)} autofocus>
          <Icon name="undo" size={14} />Restore
        </button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 1600;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.45);
  }
  .dialog {
    width: 460px;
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
    padding: 10px 14px;
  }
  header {
    font-weight: 600;
    border-bottom: 1px solid var(--border);
    color: var(--text);
  }
  header :global(svg) {
    color: var(--warning);
  }
  footer {
    justify-content: flex-end;
    border-top: 1px solid var(--border);
  }
  .body {
    padding: 14px;
  }
  .body p {
    margin: 0 0 10px;
    line-height: 1.5;
  }
  .body p:last-child {
    margin-bottom: 0;
  }
  .card {
    margin-bottom: 10px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-input);
  }
  .name {
    font-weight: 600;
    font-size: 14px;
  }
  .meta {
    margin-top: 2px;
    color: var(--text-dim);
  }
  .path {
    margin-top: 2px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--text-faint);
    font-size: 11px;
  }
</style>
