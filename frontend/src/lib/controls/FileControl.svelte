<!-- Chooses a file from disk (e.g. a .cube LUT). Allowed extensions come
     from the spec's options. -->
<script lang="ts">
  import { api } from '../api'
  import { app } from '../state.svelte'
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()
  let path = $derived(String(value ?? ''))
  let name = $derived(path ? path.split(/[\\/]/).pop() : '')

  async function choose() {
    try {
      const p = await api.pickFile(spec.label, (spec.options ?? []).map((o) => o.value))
      if (p) onchange(p, false)
    } catch (e) {
      app.error(e)
    }
  }
</script>

<Field label={spec.label} help={spec.help}>
  <div class="file">
    <span class="name" class:empty={!path} title={path}>{name || 'No file chosen'}</span>
    <button class="btn small" onclick={choose}>Choose…</button>
    {#if path}<button class="btn small ghost" onclick={() => onchange('', false)} aria-label="Clear">✕</button>{/if}
  </div>
</Field>

<style>
  .file {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    padding: 3px 6px;
    border: 1px solid var(--border);
    border-radius: 3px;
    background: var(--bg-input);
  }
  .name.empty {
    color: var(--text-faint);
  }
</style>
