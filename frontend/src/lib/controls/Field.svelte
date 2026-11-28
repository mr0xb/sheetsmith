<!-- Label row shared by controls. Double-clicking the label resets to default. -->
<script lang="ts">
  import type { Snippet } from 'svelte'
  let {
    label,
    help = '',
    onreset,
    inline = false,
    children,
    trailing,
  }: {
    label: string
    help?: string
    onreset?: () => void
    inline?: boolean
    children?: Snippet
    trailing?: Snippet
  } = $props()
</script>

<div class="field" class:inline>
  <div class="head">
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <span class="label" title={help || (onreset ? 'Double-click to reset' : '')} ondblclick={onreset}>{label}</span>
    {@render trailing?.()}
  </div>
  {@render children?.()}
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .field.inline {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    min-height: 20px;
  }
  .label {
    color: var(--text-dim);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: default;
  }
</style>
