<script lang="ts">
  import { api } from '../../lib/api'
  import { runCommand } from '../../lib/commands'
  import ParamForm from '../../lib/controls/ParamForm.svelte'
  import { app } from '../../lib/state.svelte'
  import type { Spec, Values } from '../../lib/types'
  import Icon from '../Icon.svelte'
  import Panel from '../Panel.svelte'

  let s = $derived(app.primary!)
  const sizeSpecs: Spec[] = [
    { key: 'w', label: 'Width', kind: 'length', default: 144, min: 9, max: 2000, group: 'Size' },
    { key: 'h', label: 'Height', kind: 'length', default: 144, min: 9, max: 2000, group: 'Size' },
  ]
</script>

<Panel id="placement" title="Placement" icon="sticker">
  {#snippet actions()}
    <button class="btn ghost icon small" title="Rotate left" onclick={() => runCommand('sticker.rotateLeft')}><Icon name="rotate-ccw" size={14} /></button>
    <button class="btn ghost icon small" title="Rotate right" onclick={() => runCommand('sticker.rotateRight')}><Icon name="rotate-cw" size={14} /></button>
    <button class="btn ghost icon small" title="Reset placement" onclick={() => runCommand('sticker.resetTransform')}><Icon name="undo" size={14} /></button>
  {/snippet}
  {#if s.warning}
    <div class="notice"><Icon name="alert" size={14} /><span>{s.warning}</span></div>
  {/if}
  <div class="name">
    <input
      class="input"
      value={s.name}
      title={s.source}
      onchange={(e) => {
        const name = e.currentTarget.value
        app.act(() => api.rename(s.id, name))
      }}
    />
  </div>
  {#if app.view?.arrange}
    {@const cell = app.view.cells[s.cell]}
    {#if cell}
      <div class="size">
        <ParamForm
          specs={sizeSpecs}
          values={{ w: cell.rect.w, h: cell.rect.h }}
          onchange={(v: Values) => {
            const w = Number(v.w), h = Number(v.h)
            const ar = cell.rect.w / cell.rect.h
            // Keep the aspect ratio: whichever side changed drives the other.
            if (Math.abs(w - cell.rect.w) > 0.01) app.setStickerSize(s.id, w, w / ar)
            else app.setStickerSize(s.id, h * ar, h)
          }}
        />
        <button class="btn small ghost" disabled={!s.size} onclick={() => app.setStickerSize(s.id, 0, 0)} title="Use the layout's default size">Reset size</button>
      </div>
    {/if}
  {/if}
  <ParamForm
    specs={(app.caps?.transform ?? []).filter((t) => !(t.key === 'fit' && s.text && !s.source))}
    values={s.transform}
    onchange={(v: Values, c: boolean) => app.setTransform(s.id, v, c)}
  />
  {#if app.selection.length > 1}
    <button class="btn small copy" onclick={() => runCommand('sticker.copyBorder')}>
      <Icon name="square" size={13} />Apply this sticker's border to {app.selection.length - 1} other(s)
    </button>
    <button class="btn small copy" onclick={() => runCommand('sticker.copyAll')}>
      <Icon name="copy" size={13} />Apply placement + adjustments to {app.selection.length - 1} other(s)
    </button>
  {/if}
</Panel>

<style>
  .name {
    margin-bottom: 10px;
  }
  .size {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 12px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--border);
  }
  .size .btn {
    align-self: flex-end;
  }
  .notice {
    display: flex;
    gap: 8px;
    margin-bottom: 10px;
    padding: 8px;
    border: 1px solid var(--warning);
    border-radius: 4px;
    color: var(--text);
    line-height: 1.45;
    user-select: text;
  }
  .notice :global(svg) {
    flex: none;
    color: var(--warning);
  }
  .name .input {
    width: 100%;
  }
  .copy {
    width: 100%;
    margin-top: 8px;
  }
  .copy:first-of-type {
    margin-top: 12px;
  }
</style>
