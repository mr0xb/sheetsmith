<script lang="ts">
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()
  // Short option lists render as a segmented control, longer ones as a dropdown.
  let segmented = $derived((spec.options?.length ?? 0) <= 3 && (spec.options ?? []).every((o) => o.label.length <= 14))
</script>

<Field label={spec.label} help={spec.help}>
  {#if segmented}
    <div class="seg">
      {#each spec.options ?? [] as o (o.value)}
        <button class:active={value === o.value} onclick={() => onchange(o.value, false)}>{o.label}</button>
      {/each}
    </div>
  {:else}
    <select class="input" value={String(value)} onchange={(e) => onchange(e.currentTarget.value, false)}>
      {#each spec.options ?? [] as o (o.value)}
        <option value={o.value}>{o.label}</option>
      {/each}
    </select>
  {/if}
</Field>

<style>
  .seg {
    display: flex;
    border: 1px solid var(--border);
    border-radius: 4px;
    overflow: hidden;
  }
  .seg button {
    flex: 1;
    height: 24px;
    padding: 0 6px;
    border: none;
    border-right: 1px solid var(--border);
    background: var(--bg-input);
    color: var(--text-dim);
    cursor: pointer;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .seg button:last-child {
    border-right: none;
  }
  .seg button:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .seg button.active {
    background: var(--accent-soft);
    color: var(--text);
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  select {
    width: 100%;
  }
</style>
