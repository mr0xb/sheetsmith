<script lang="ts">
  import { api } from '../../lib/api'
  import { runCommand } from '../../lib/commands'
  import ParamForm from '../../lib/controls/ParamForm.svelte'
  import { app } from '../../lib/state.svelte'
  import type { Values } from '../../lib/types'
  import { formatLength } from '../../lib/units'
  import Icon from '../Icon.svelte'
  import Panel from '../Panel.svelte'

  let cfg = $derived(app.view!.layout)
  let info = $derived(app.caps?.layouts.find((l) => l.id === cfg.type))
  let view = $derived(app.view!)
  let used = $derived(view.stickers.filter((s) => s.onSheet).length)
  let isTemplate = $derived(cfg.type === 'labels')
  let templateId = $derived(String(cfg.values.template ?? ''))
  let isUserTemplate = $derived(templateId.startsWith('user-'))
  let naming = $state(false)
  let templateName = $state('')

  function set(values: Values, continuous: boolean) {
    app.setLayout({ type: cfg.type, values }, continuous)
  }

  // A new layout starts from its defaults, except the Cricut fit, which
  // belongs to the sheet rather than the layout.
  function changeType(type: string) {
    const { cricut, cricutArea } = cfg.values
    app.setLayout({ type, values: cricut ? { cricut, cricutArea } : {} })
  }

  async function saveTemplate() {
    try {
      app.caps = await api.saveTemplate(templateName)
      await app.refresh()
      naming = false
      app.toast(`Saved template “${templateName}”`, 'success')
      templateName = ''
    } catch (e) {
      app.error(e)
    }
  }

  async function deleteTemplate() {
    try {
      app.caps = await api.deleteTemplate(templateId)
      app.setLayout({ type: 'labels', values: { ...cfg.values, template: 'custom' } })
    } catch (e) {
      app.error(e)
    }
  }
</script>

<Panel id="layout" title="Layout" icon="grid">
  <div class="rows">
    <select class="input" value={cfg.type} onchange={(e) => changeType(e.currentTarget.value)}>
      {#each app.caps?.layouts ?? [] as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
    </select>
    {#if info}
      <ParamForm specs={info.params} values={cfg.values} onchange={set} />
    {/if}

    {#if isTemplate && templateId === 'custom'}
      {#if naming}
        <div class="inline">
          <!-- svelte-ignore a11y_autofocus -->
          <input class="input" placeholder="Template name" bind:value={templateName} autofocus onkeydown={(e) => e.key === 'Enter' && saveTemplate()} />
          <button class="btn small primary" disabled={!templateName.trim()} onclick={saveTemplate}>Save</button>
          <button class="btn small ghost" onclick={() => (naming = false)}>Cancel</button>
        </div>
      {:else}
        <button class="btn small" onclick={() => (naming = true)}><Icon name="save" size={13} />Save as template…</button>
      {/if}
    {/if}
    {#if isUserTemplate}
      <button class="btn small" onclick={deleteTemplate}><Icon name="trash" size={13} />Delete this saved template</button>
    {/if}

    <div class="summary muted">
      {#if view.arrange}
        {view.stickers.length} sticker(s) on {view.pages} page(s)
      {:else}
        {view.perPage} per page{#if view.cells[0]}&nbsp;· {formatLength(view.cells[0].rect.w, app.unit)} × {formatLength(view.cells[0].rect.h, app.unit)}{/if}
        · {used} / {view.cells.length} filled
      {/if}
    </div>

    <div class="pages">
      <span class="muted">Pages</span>
      <span class="count">{view.pages}</span>
      <button class="btn small" onclick={() => app.act(api.addPage)} disabled={view.arrange === 'pack'} title={view.arrange === 'pack' ? 'Auto-pack adds pages as needed' : 'Add a page'}>
        <Icon name="plus" size={13} />Add
      </button>
      <button class="btn small" onclick={() => app.act(api.removeEmptyPages)} disabled={view.pages < 2}>Remove empty</button>
    </div>

    <div class="buttons">
      <button class="btn small" onclick={() => runCommand('sheet.arrange')} disabled={!view.stickers.length}>
        {view.arrange ? 'Re-pack' : 'Auto-arrange'}
      </button>
      <button class="btn small" onclick={() => runCommand('sticker.fill')} disabled={!app.primary}>Fill with selected</button>
    </div>
  </div>
</Panel>

<style>
  .rows {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .summary {
    font-size: 11px;
  }
  .buttons,
  .pages,
  .inline {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .buttons .btn {
    flex: 1;
  }
  .inline .input {
    flex: 1;
  }
  .pages .count {
    flex: 1;
    font-weight: 600;
  }
</style>
