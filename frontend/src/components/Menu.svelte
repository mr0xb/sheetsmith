<!-- A dropdown/context menu listing commands by ID ('-' = separator). -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { formatShortcut, getCommand, runCommand } from '../lib/commands'
  import Icon from './Icon.svelte'

  let { items, x, y, onclose }: { items: string[]; x: number; y: number; onclose: () => void } = $props()

  let el: HTMLDivElement
  let pos = $state({ x: 0, y: 0 })

  onMount(() => {
    // Keep the menu on screen.
    const r = el.getBoundingClientRect()
    pos = {
      x: Math.min(x, window.innerWidth - r.width - 4),
      y: Math.min(y, window.innerHeight - r.height - 4),
    }
    const close = (e: Event) => {
      if (!el.contains(e.target as Node)) onclose()
    }
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onclose()
    setTimeout(() => window.addEventListener('pointerdown', close, true))
    window.addEventListener('keydown', key)
    window.addEventListener('blur', onclose)
    return () => {
      window.removeEventListener('pointerdown', close, true)
      window.removeEventListener('keydown', key)
      window.removeEventListener('blur', onclose)
    }
  })

  function pick(id: string) {
    onclose()
    runCommand(id)
  }
</script>

<div class="menu" bind:this={el} style="left:{pos.x || x}px; top:{pos.y || y}px" role="menu">
  {#each items as id, i (id + i)}
    {#if id === '-'}
      <div class="sep"></div>
    {:else}
      {@const c = getCommand(id)}
      {#if c}
        {@const enabled = c.enabled?.() ?? true}
        <button class="item" role="menuitem" disabled={!enabled} onclick={() => pick(id)}>
          <span class="check">{#if c.checked?.()}<Icon name="check" size={13} />{/if}</span>
          <span class="label">{c.label}</span>
          <span class="kbd">{formatShortcut(c.shortcut)}</span>
        </button>
      {/if}
    {/if}
  {/each}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 1000;
    min-width: 220px;
    padding: 4px;
    background: var(--bg-menu);
    border: 1px solid var(--border);
    border-radius: 6px;
    box-shadow: var(--menu-shadow);
  }
  .item {
    display: flex;
    align-items: center;
    width: 100%;
    height: 26px;
    padding: 0 8px 0 4px;
    border: none;
    border-radius: 4px;
    background: transparent;
    text-align: left;
    cursor: pointer;
  }
  .item:hover:not(:disabled) {
    background: var(--accent);
    color: var(--accent-text);
  }
  .item:hover:not(:disabled) .kbd {
    color: inherit;
  }
  .item:disabled {
    color: var(--text-faint);
    cursor: default;
  }
  .check {
    width: 20px;
    display: inline-flex;
    justify-content: center;
  }
  .label {
    flex: 1;
  }
  .kbd {
    margin-left: 24px;
    color: var(--text-faint);
    font-size: 11px;
  }
  .sep {
    height: 1px;
    margin: 4px 6px;
    background: var(--border);
  }
</style>
