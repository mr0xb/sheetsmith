<script lang="ts">
  import ParamForm from '../../lib/controls/ParamForm.svelte'
  import { app } from '../../lib/state.svelte'
  import type { Page, PageSize, Spec, Values } from '../../lib/types'
  import { formatLength } from '../../lib/units'
  import Icon from '../Icon.svelte'
  import Panel from '../Panel.svelte'

  let page = $derived(app.view!.page)
  let groups = $derived.by(() => {
    const m = new Map<string, PageSize[]>()
    for (const p of app.caps?.pages ?? []) m.set(p.group, [...(m.get(p.group) ?? []), p])
    return [...m]
  })

  // Custom size + background reuse the generic form controls.
  const customSpecs: Spec[] = [
    { key: 'customW', label: 'Width', kind: 'length', default: 612, min: 72, max: 7200 },
    { key: 'customH', label: 'Height', kind: 'length', default: 792, min: 72, max: 7200 },
  ]
  const bgSpecs: Spec[] = [{ key: 'background', label: 'Paper color', kind: 'color', default: '#ffffff' }]

  function update(patch: Partial<Page>, continuous = false) {
    app.setPage({ ...$state.snapshot(page), ...patch }, continuous)
  }
</script>

<Panel id="page" title="Page" icon="portrait">
  <div class="rows">
    <select class="input" value={page.sizeId} onchange={(e) => update({ sizeId: e.currentTarget.value })}>
      {#each groups as [g, sizes] (g)}
        <optgroup label={g}>
          {#each sizes ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </optgroup>
      {/each}
      <option value="custom">Custom size…</option>
    </select>

    {#if page.sizeId === 'custom'}
      <ParamForm specs={customSpecs} values={page as unknown as Values} onchange={(v) => update(v as Partial<Page>)} />
    {/if}

    <div class="orient">
      <span class="muted">Orientation</span>
      <div class="seg">
        <button class:active={!page.landscape} title="Portrait" onclick={() => update({ landscape: false })}>
          <Icon name="portrait" size={15} />
        </button>
        <button class:active={page.landscape} title="Landscape" onclick={() => update({ landscape: true })}>
          <Icon name="landscape" size={15} />
        </button>
      </div>
    </div>

    <ParamForm specs={bgSpecs} values={page as unknown as Values} onchange={(v, c) => update(v as Partial<Page>, c)} />

    <div class="muted dims">{formatLength(app.view!.pageW, app.unit)} × {formatLength(app.view!.pageH, app.unit)}</div>
  </div>
</Panel>

<style>
  .rows {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .orient {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .seg {
    display: flex;
    border: 1px solid var(--border);
    border-radius: 4px;
    overflow: hidden;
  }
  .seg button {
    width: 34px;
    height: 24px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    background: var(--bg-input);
    color: var(--text-dim);
    cursor: pointer;
  }
  .seg button.active {
    background: var(--accent-soft);
    color: var(--text);
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .dims {
    font-size: 11px;
  }
</style>
