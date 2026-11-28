<script lang="ts">
  import { app } from '../lib/state.svelte'
  import Icon from './Icon.svelte'
</script>

<div class="toasts">
  {#each app.toasts as t (t.id)}
    <div class="toast {t.kind}">
      <Icon name={t.kind === 'error' ? 'circle-x' : t.kind === 'success' ? 'circle-check' : 'info'} size={15} />
      <span class="text">{t.text}</span>
      {#if t.action}
        <button class="btn small" onclick={() => { t.action!.run(); app.dismiss(t.id) }}>{t.action.label}</button>
      {/if}
      <button class="btn ghost icon small" onclick={() => app.dismiss(t.id)} aria-label="Dismiss"><Icon name="x" size={13} /></button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    left: 50%;
    bottom: 40px;
    transform: translateX(-50%);
    z-index: 2000;
    display: flex;
    flex-direction: column;
    gap: 6px;
    align-items: center;
    pointer-events: none;
  }
  .toast {
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: 560px;
    padding: 6px 6px 6px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-menu);
    box-shadow: var(--menu-shadow);
    pointer-events: auto;
  }
  .toast.error {
    border-color: var(--danger);
  }
  .toast.error :global(svg:first-child) {
    color: var(--danger);
  }
  .toast.success :global(svg:first-child) {
    color: var(--success);
  }
  .text {
    flex: 1;
    user-select: text;
  }
</style>
