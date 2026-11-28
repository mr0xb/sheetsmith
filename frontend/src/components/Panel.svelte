<!-- Collapsible dock panel. Collapsed state persists in prefs. -->
<script lang="ts">
  import type { Snippet } from 'svelte'
  import { app } from '../lib/state.svelte'
  import Icon, { type IconName } from './Icon.svelte'

  let {
    id,
    title,
    icon,
    children,
    actions,
    grow = false,
  }: { id: string; title: string; icon?: IconName; children: Snippet; actions?: Snippet; grow?: boolean } = $props()

  let collapsed = $derived(!!app.prefs.collapsed[id])
</script>

<section class="panel" class:grow={grow && !collapsed}>
  <header>
    <button class="toggle" onclick={() => (app.prefs.collapsed[id] = !collapsed)}>
      <Icon name={collapsed ? 'chevron-right' : 'chevron-down'} size={13} />
      {#if icon}<Icon name={icon} size={13} />{/if}
      <span>{title}</span>
    </button>
    <div class="actions">{@render actions?.()}</div>
  </header>
  {#if !collapsed}
    <div class="body">{@render children()}</div>
  {/if}
</section>

<style>
  .panel {
    display: flex;
    flex-direction: column;
    border-bottom: 1px solid var(--border);
    background: var(--bg-panel);
    min-height: 0;
  }
  .panel.grow {
    flex: 1;
  }
  header {
    display: flex;
    align-items: center;
    height: 28px;
    padding-right: 4px;
    background: var(--bg-panel-head);
    border-bottom: 1px solid var(--border);
  }
  .toggle {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 5px;
    height: 100%;
    padding: 0 8px;
    border: none;
    background: transparent;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.03em;
    text-transform: uppercase;
    color: var(--text-dim);
    cursor: pointer;
    text-align: left;
  }
  .toggle:hover {
    color: var(--text);
  }
  .actions {
    display: flex;
    gap: 2px;
  }
  .body {
    padding: 10px;
    overflow: auto;
    min-height: 0;
  }
  .grow .body {
    flex: 1;
  }
</style>
