<!-- Renders a form from a list of Specs. Used by every pluggable feature:
     layouts, adjustments, sticker placement and exporters. -->
<script lang="ts">
  import type { Spec, Values } from '../types'
  import { controls } from './registry'

  let {
    specs,
    values,
    onchange,
    showGroups = true,
  }: {
    specs: Spec[]
    values: Values
    onchange: (values: Values, continuous: boolean) => void
    showGroups?: boolean
  } = $props()

  const visible = (s: Spec) => !s.showIf || s.showIf.in.includes(String(values[s.showIf.key] ?? ''))

  // Group consecutive specs by their group name, preserving order.
  let groups = $derived.by(() => {
    const out: { name: string; specs: Spec[] }[] = []
    for (const s of specs.filter(visible)) {
      const name = s.group ?? ''
      if (!out.length || out.at(-1)!.name !== name) out.push({ name, specs: [] })
      out.at(-1)!.specs.push(s)
    }
    return out
  })

  function set(key: string, v: unknown, continuous: boolean) {
    onchange({ ...values, [key]: v }, continuous)
  }
</script>

<div class="form">
  {#each groups as g (g.name + g.specs[0].key)}
    {#if showGroups && g.name}
      <div class="group">{g.name}</div>
    {/if}
    {#each g.specs as spec (spec.key)}
      {@const Control = controls[spec.kind]}
      {#if Control}
        <Control {spec} value={values[spec.key] ?? spec.default} onchange={(v, c) => set(spec.key, v, c)} />
      {/if}
    {/each}
  {/each}
</div>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .group {
    margin-top: 4px;
    font-size: 10px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--text-faint);
  }
  .group:first-child {
    margin-top: 0;
  }
</style>
