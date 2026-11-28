<!-- Lists the images the open project can't find and lets the user locate
     each one. Picking a file also relinks other missing images that have the
     same name in that folder. -->
<script lang="ts">
  import { closeRelink, locate, relink } from '../lib/projectFiles.svelte'
  import Icon from './Icon.svelte'

  const users = (names: string[]) =>
    names.length === 1 ? `Used by ${names[0]}` : `Used by ${names.length} stickers: ${names.slice(0, 3).join(', ')}${names.length > 3 ? '…' : ''}`
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && closeRelink()} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && closeRelink()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="relink-title">
    <header>
      <span id="relink-title">Missing images</span>
      <button class="btn ghost icon" onclick={closeRelink} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>
    <div class="body">
      {#if relink.missing.length}
        <p class="muted">
          {#if relink.missing.length === 1}
            This image isn’t where the project expects. Locate it to relink every sticker that uses it.
          {:else}
            These {relink.missing.length} images aren’t where the project expects. Locate one, and any others with the same names in
            its folder are relinked too.
          {/if}
        </p>
        <ul class="list">
          {#each relink.missing as m (m.source)}
            <li>
              <span class="icon"><Icon name="alert" size={16} /></span>
              <div class="info">
                <div class="name">{m.name}</div>
                <div class="path" title={m.source}>{m.source}</div>
                <div class="users">{users(m.stickers)}</div>
              </div>
              <button class="btn small" disabled={!!relink.locating} onclick={() => locate(m.source)}>
                {#if relink.locating === m.source}<span class="spin"><Icon name="loader" size={14} /></span>{:else}<Icon
                    name="open"
                    size={14}
                  />{/if}Locate…
              </button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="done"><Icon name="circle-check" size={16} />Every image in this project was found.</p>
      {/if}
    </div>
    <footer>
      <button class="btn" onclick={closeRelink}>Close</button>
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
    width: 560px;
    max-height: 80vh;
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
    justify-content: flex-end;
    border-top: 1px solid var(--border);
  }
  .body {
    padding: 14px;
    overflow: auto;
  }
  .body > p {
    margin: 0 0 12px;
    line-height: 1.5;
  }
  .list {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .icon {
    color: var(--danger);
    display: flex;
  }
  .info {
    flex: 1;
    min-width: 0;
  }
  .name {
    font-weight: 600;
  }
  .path,
  .users {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--text-dim);
    font-size: 11px;
  }
  .users {
    color: var(--text-faint);
  }
  .done {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    color: var(--success);
  }
  .spin {
    display: inline-flex;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
