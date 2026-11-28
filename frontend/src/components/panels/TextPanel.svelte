<!-- Text layer of the selected sticker: the text, font and style. -->
<script lang="ts">
  import { tick } from 'svelte'
  import ParamForm from '../../lib/controls/ParamForm.svelte'
  import Field from '../../lib/controls/Field.svelte'
  import { app } from '../../lib/state.svelte'
  import { textUI } from '../../lib/text.svelte'
  import { mergeUI, remerge, templateOf } from '../../lib/merge.svelte'
  import type { TextLayer, Values } from '../../lib/types'
  import Icon from '../Icon.svelte'
  import Panel from '../Panel.svelte'

  let s = $derived(app.primary!)
  let layer = $derived(s.text!)
  let area = $state<HTMLTextAreaElement>()
  let focused = $state(false)
  let draft = $state('')
  let draftFor = ''

  textUI.load()

  // Follow the model, except while the user is typing in this sticker's text.
  $effect(() => {
    const t = layer.text
    if (!focused || draftFor !== s.id) {
      draft = t
      draftFor = s.id
    }
  })

  $effect(() => {
    if (textUI.wantFocus && area) {
      textUI.wantFocus = false
      tick().then(() => {
        area?.focus()
        area?.select()
      })
    }
  })

  let fonts = $derived(textUI.options?.fonts ?? [])
  let builtin = $derived(fonts.filter((f) => f.builtin))
  let system = $derived(fonts.filter((f) => !f.builtin))
  let missing = $derived(!!textUI.options && !fonts.some((f) => f.name.toLowerCase() === layer.font.toLowerCase()))

  let tpl = $derived(templateOf(s))
  let labelCount = $derived(tpl ? (app.view?.stickers.filter((x) => x.mergedFrom?.template === tpl!.id).length ?? 0) : 0)
  const base = (p: string) => p.split(/[\\/]/).pop()

  function update(patch: Partial<TextLayer>, continuous: boolean) {
    app.setText(s.id, { ...$state.snapshot(layer), ...patch }, continuous)
  }
</script>

<Panel id="text" title="Text" icon="type">
  {#if s.merge}
    <div class="merge">
      <div><b>Mail merge template</b> · {labelCount} label{labelCount === 1 ? '' : 's'} from {base(s.merge.path)}</div>
      <div class="muted">Edit the text and style here, then update the labels.</div>
      <div class="actions">
        <button class="btn small" onclick={() => remerge(s.id)}><Icon name="refresh" size={13} />Update labels</button>
        <button class="btn small ghost" onclick={() => (mergeUI.open = true)}>Merge options…</button>
      </div>
    </div>
  {:else if s.mergedFrom && tpl}
    <div class="merge">
      <div>Mail merge label · row {s.mergedFrom.row + 1}</div>
      <div class="muted">Edits here are replaced when the labels are updated from the template.</div>
      <div class="actions">
        <button class="btn small" onclick={() => app.select(tpl!.id)}>Edit template</button>
      </div>
    </div>
  {/if}
  <textarea
    class="input text"
    rows="4"
    spellcheck="false"
    placeholder="Type the sticker's text"
    bind:this={area}
    bind:value={draft}
    oninput={() => update({ text: draft }, true)}
    onfocus={() => (focused = true)}
    onblur={() => (focused = false)}
  ></textarea>

  <div class="font">
    <Field label="Font">
      <select class="input" value={layer.font} onchange={(e) => update({ font: e.currentTarget.value }, false)}>
        {#if missing}
          <option value={layer.font}>{layer.font} (not installed)</option>
        {/if}
        <optgroup label="Bundled">
          {#each builtin as f (f.name)}<option value={f.name}>{f.name}</option>{/each}
        </optgroup>
        {#if system.length}
          <optgroup label="Installed on this computer">
            {#each system as f (f.name)}<option value={f.name}>{f.name}</option>{/each}
          </optgroup>
        {/if}
      </select>
    </Field>
    {#if missing}
      <div class="notice">
        <Icon name="alert" size={14} />
        <span>“{layer.font}” isn't installed on this computer, so {textUI.options?.defaultFont} is used instead.</span>
      </div>
    {/if}
  </div>

  {#if textUI.options}
    <ParamForm specs={textUI.options.style} values={layer.style} onchange={(v: Values, c: boolean) => update({ style: v }, c)} />
  {/if}
</Panel>

<style>
  .text {
    width: 100%;
    min-height: 64px;
    height: auto;
    padding: 6px 8px;
    resize: vertical;
    font: inherit;
    line-height: 1.4;
  }
  .font {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 10px 0 12px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--border);
  }
  select {
    width: 100%;
  }
  .merge {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 10px;
    padding: 8px;
    border: 1px solid var(--accent);
    border-radius: 4px;
    background: var(--accent-soft);
    line-height: 1.4;
  }
  .merge .actions {
    display: flex;
    gap: 6px;
    margin-top: 4px;
  }
  .notice {
    display: flex;
    gap: 8px;
    padding: 8px;
    border: 1px solid var(--warning);
    border-radius: 4px;
    line-height: 1.45;
  }
  .notice :global(svg) {
    flex: none;
    color: var(--warning);
  }
</style>
