<!-- The selected sticker's adjustment stack (like adjustment layers).
     Controls are generated from each adjustment's Go-side param specs. -->
<script lang="ts">
  import { api } from '../../lib/api'
  import { runCommand } from '../../lib/commands'
  import ParamForm from '../../lib/controls/ParamForm.svelte'
  import { app } from '../../lib/state.svelte'
  import type { AdjustmentInstance, Values } from '../../lib/types'
  import Icon from '../Icon.svelte'
  import Panel from '../Panel.svelte'
  import Popover from '../Popover.svelte'

  let s = $derived(app.primary!)
  let stack = $derived(s.adjustments)
  let infos = $derived(new Map((app.caps?.adjustments ?? []).map((a) => [a.id, a])))
  let categories = $derived.by(() => {
    const m = new Map<string, NonNullable<typeof app.caps>['adjustments']>()
    for (const a of app.caps?.adjustments ?? []) m.set(a.category, [...(m.get(a.category) ?? []), a])
    return [...m]
  })
  let collapsed = $state<Record<string, boolean>>({})
  let picker = $state(false)
  let presetMenu = $state(false)
  let presetBtn: HTMLButtonElement | undefined = $state()
  let addBtn: HTMLButtonElement | undefined = $state()
  let presetName = $state('')

  // Presets apply to every selected sticker.
  async function applyPreset(name: string, append: boolean) {
    presetMenu = false
    await app.act(() => api.applyPreset($state.snapshot(app.selection), name, append))
  }

  async function savePreset() {
    try {
      app.presets = await api.savePreset(presetName, snap())
      app.toast(`Saved preset “${presetName}”`, 'success')
      presetName = ''
    } catch (e) {
      app.error(e)
    }
  }

  async function deletePreset(name: string) {
    try {
      app.presets = await api.deletePreset(name)
    } catch (e) {
      app.error(e)
    }
  }

  function commit(next: AdjustmentInstance[], continuous = false) {
    app.setAdjustments(s.id, next, continuous)
  }

  const snap = () => $state.snapshot(stack) as AdjustmentInstance[]

  async function add(type: string) {
    picker = false
    try {
      const inst = await api.newAdjustment(type)
      commit([...snap(), inst])
    } catch (e) {
      app.error(e)
    }
  }

  function update(i: number, patch: Partial<AdjustmentInstance>, continuous = false) {
    const next = snap()
    next[i] = { ...next[i], ...patch }
    commit(next, continuous)
  }

  function remove(i: number) {
    const next = snap()
    next.splice(i, 1)
    commit(next)
  }

  function move(i: number, d: number) {
    const next = snap()
    const [it] = next.splice(i, 1)
    next.splice(i + d, 0, it)
    commit(next)
  }

  function reset(i: number) {
    const info = infos.get(stack[i].type)
    if (info) update(i, { values: Object.fromEntries(info.params.map((p) => [p.key, p.default])) })
  }
</script>

<Panel id="adjustments" title="Adjustments" icon="sliders">
  {#snippet actions()}
    <div class="add-wrap">
      <button class="btn ghost small" bind:this={presetBtn} onclick={() => (presetMenu = !presetMenu)}><Icon name="sliders" size={13} />Presets</button>
      {#if presetMenu}
        <Popover anchor={presetBtn} width={250} onclose={() => (presetMenu = false)}>
        <div class="picker">
          <div class="cat">Apply to {app.selection.length > 1 ? `${app.selection.length} stickers` : 'sticker'}</div>
          {#each app.presets as p (p.name)}
            <div class="preset-row">
              <button class="grow" title="Replace adjustments with this preset" onclick={() => applyPreset(p.name, false)}>{p.name}</button>
              <button class="mini" title="Add on top of existing adjustments" onclick={() => applyPreset(p.name, true)}><Icon name="plus" size={12} /></button>
              {#if !p.builtin}
                <button class="mini" title="Delete preset" onclick={() => deletePreset(p.name)}><Icon name="trash" size={12} /></button>
              {/if}
            </div>
          {/each}
          {#if stack.length}
            <div class="cat">Save current stack</div>
            <div class="save">
              <input class="input" placeholder="Preset name" bind:value={presetName} onkeydown={(e) => e.key === 'Enter' && presetName.trim() && savePreset()} />
              <button class="btn small primary" disabled={!presetName.trim()} onclick={savePreset}>Save</button>
            </div>
          {/if}
        </div>
        </Popover>
      {/if}
    </div>
    <div class="add-wrap">
      <button class="btn ghost small" bind:this={addBtn} onclick={() => (picker = !picker)}><Icon name="plus" size={14} />Add</button>
      {#if picker}
        <Popover anchor={addBtn} width={210} onclose={() => (picker = false)}>
        <div class="picker">
          {#each categories as [cat, list] (cat)}
            <div class="cat">{cat}</div>
            {#each list ?? [] as a (a.id)}
              <button onclick={() => add(a.id)}>{a.name}</button>
            {/each}
          {/each}
        </div>
        </Popover>
      {/if}
    </div>
  {/snippet}

  {#if !stack.length}
    <p class="hint muted">No adjustments yet. Use <b>Add</b> to stack brightness, color, effects and more. Each sticker has its own stack.</p>
  {/if}

  <div class="stack">
    {#each stack as inst, i (inst.id)}
      {@const info = infos.get(inst.type)}
      {#if info}
        <div class="card" class:disabled={!inst.enabled}>
          <div class="head">
            <button class="btn ghost icon small" onclick={() => (collapsed[inst.id] = !collapsed[inst.id])} aria-label="Toggle">
              <Icon name={collapsed[inst.id] ? 'chevron-right' : 'chevron-down'} size={13} />
            </button>
            <span class="title">{info.name}</span>
            <button class="btn ghost icon small" title={inst.enabled ? 'Hide' : 'Show'} onclick={() => update(i, { enabled: !inst.enabled })}>
              <Icon name={inst.enabled ? 'eye' : 'eye-off'} size={13} />
            </button>
            <button class="btn ghost icon small" title="Move up" disabled={i === 0} onclick={() => move(i, -1)}><Icon name="chevron-up" size={13} /></button>
            <button class="btn ghost icon small" title="Move down" disabled={i === stack.length - 1} onclick={() => move(i, 1)}><Icon name="chevron-down" size={13} /></button>
            <button class="btn ghost icon small" title="Reset" onclick={() => reset(i)}><Icon name="undo" size={13} /></button>
            <button class="btn ghost icon small" title="Remove" onclick={() => remove(i)}><Icon name="trash" size={13} /></button>
          </div>
          {#if !collapsed[inst.id]}
            <div class="body">
              <ParamForm specs={info.params} values={inst.values} onchange={(v: Values, c: boolean) => update(i, { values: v }, c)} />
            </div>
          {/if}
        </div>
      {/if}
    {/each}
  </div>

  {#if stack.length || app.selection.length > 1}
    <div class="footer">
      {#if app.selection.length > 1}
        <button class="btn small" onclick={() => runCommand('sticker.copyAdjustments')}>
          <Icon name="copy" size={13} />Copy to {app.selection.length - 1} selected
        </button>
      {/if}
      {#if stack.length}
        <button class="btn small" onclick={() => commit([])}>Clear all</button>
      {/if}
    </div>
  {/if}
</Panel>

<style>
  .hint {
    margin: 2px 0 6px;
    line-height: 1.5;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .card {
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg-app);
  }
  .card.disabled .body,
  .card.disabled .title {
    opacity: 0.45;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 1px;
    height: 28px;
    padding: 0 3px;
    border-bottom: 1px solid var(--border);
  }
  .head .btn {
    width: 22px;
    color: var(--text-dim);
  }
  .title {
    flex: 1;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .body {
    padding: 8px 10px 10px;
  }
  .footer {
    display: flex;
    gap: 6px;
    margin-top: 10px;
  }
  .footer .btn {
    flex: 1;
  }
  .add-wrap {
    position: relative;
  }
  .picker .cat {
    padding: 6px 8px 2px;
    font-size: 10px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--text-faint);
  }
  .picker > button,
  .preset-row button {
    display: block;
    width: 100%;
    height: 26px;
    padding: 0 10px;
    border: none;
    border-radius: 4px;
    background: transparent;
    text-align: left;
    cursor: pointer;
  }
  .picker > button:hover,
  .preset-row button:hover {
    background: var(--accent);
    color: var(--accent-text);
  }
  .preset-row {
    display: flex;
    gap: 2px;
  }
  .preset-row .grow {
    flex: 1;
  }
  .preset-row .mini {
    width: 26px;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0;
    color: var(--text-dim);
  }
  .save {
    display: flex;
    gap: 4px;
    padding: 4px;
  }
  .save .input {
    flex: 1;
    min-width: 0;
  }
</style>
