<script lang="ts">
  import { api } from '../../lib/api'
  import { runCommand } from '../../lib/commands'
  import ParamForm from '../../lib/controls/ParamForm.svelte'
  import { dpiLabel } from '../../lib/resolution'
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
  {#if s.dpiWarning && s.onSheet}
    <div class="notice dpi" class:very={s.dpiWarning === 'very-low'}>
      <Icon name="alert" size={14} /><span>{dpiLabel(s)}. Use a larger image, zoom out, or make the sticker smaller.</span>
    </div>
  {:else if s.onSheet && (s.effectiveDpi || s.vector)}
    <div class="resolution muted" title="Source pixels per printed inch, after fit, zoom and cropping">{dpiLabel(s)}</div>
  {/if}
  {#if app.view?.arrange}
    {@const cell = app.view.cells[s.cell]}
    {#if cell}
      <!-- The sticker's own size: a cell auto-pack turned has its footprint's sides swapped. -->
      {@const cw = cell.rotated ? cell.rect.h : cell.rect.w}
      {@const ch = cell.rotated ? cell.rect.w : cell.rect.h}
      <div class="size">
        {#if cell.rotated}
          <div class="hint"><Icon name="rotate-cw" size={13} /><span>Turned 90° on the sheet to fit more. Size and placement below are the sticker's own, before turning.</span></div>
        {/if}
        <ParamForm
          specs={sizeSpecs}
          values={{ w: cw, h: ch }}
          onchange={(v: Values) => {
            const w = Number(v.w), h = Number(v.h)
            const ar = cw / ch
            // Keep the aspect ratio: whichever side changed drives the other.
            if (Math.abs(w - cw) > 0.01) app.setStickerSize(s.id, w, w / ar)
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
  .hint {
    display: flex;
    gap: 6px;
    color: var(--text-dim);
    font-size: 11px;
    line-height: 1.4;
  }
  .hint :global(svg) {
    flex: none;
    margin-top: 1px;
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
  .notice.very {
    border-color: var(--danger);
  }
  .notice.very :global(svg) {
    color: var(--danger);
  }
  .resolution {
    margin: -4px 0 10px;
    font-size: 11px;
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
