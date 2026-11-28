<!-- Export/Print dialog warning when stickers will print below LOW_DPI,
     listing the first few by name. -->
<script lang="ts">
  import { dpiLabel, lowResStickers, lowResSummary } from '../lib/resolution'
  import { app } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let low = $derived(lowResStickers(app.view?.stickers))
  let very = $derived(low.some((s) => s.dpiWarning === 'very-low'))
</script>

{#if low.length}
  <div class="lowres" class:very role="status">
    <Icon name="alert" size={14} />
    <div>
      <p>{lowResSummary(app.view?.stickers)}</p>
      <ul>
        {#each low.slice(0, 5) as s (s.id)}
          <li title={dpiLabel(s)}>{s.name} · {s.effectiveDpi} DPI</li>
        {/each}
        {#if low.length > 5}<li>and {low.length - 5} more</li>{/if}
      </ul>
    </div>
  </div>
{/if}

<style>
  .lowres {
    display: flex;
    gap: 8px;
    margin: 12px 0 0;
    padding: 8px 10px;
    border: 1px solid var(--warning);
    border-radius: 5px;
    font-size: 11px;
    line-height: 1.5;
  }
  .lowres.very {
    border-color: var(--danger);
  }
  .lowres > :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--warning);
  }
  .lowres.very > :global(svg) {
    color: var(--danger);
  }
  p {
    margin: 0;
  }
  ul {
    margin: 4px 0 0;
    padding-left: 16px;
    color: var(--text-dim);
  }
  li {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
