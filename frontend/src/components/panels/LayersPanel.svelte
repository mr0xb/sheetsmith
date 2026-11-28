<!-- All stickers, in sheet order; off-sheet stickers listed last. -->
<script lang="ts">
  import { api, previewURL } from '../../lib/api'
  import { runCommand, stickerContextMenu } from '../../lib/commands'
  import { dpiLabel } from '../../lib/resolution'
  import { app } from '../../lib/state.svelte'
  import type { Sticker } from '../../lib/types'
  import Icon from '../Icon.svelte'
  import Menu from '../Menu.svelte'
  import Panel from '../Panel.svelte'

  let list = $derived(
    [...(app.view?.stickers ?? [])].sort((a, b) => (a.onSheet ? a.cell : 1e9) - (b.onSheet ? b.cell : 1e9)),
  )
  let editing = $state<string | null>(null)
  let ctx = $state<{ x: number; y: number } | null>(null)

  function click(e: MouseEvent, s: Sticker) {
    app.select(s.id, e.shiftKey ? 'add' : e.ctrlKey || e.metaKey ? 'toggle' : 'replace')
  }

  function rename(s: Sticker, name: string) {
    editing = null
    if (name.trim() && name !== s.name) app.act(() => api.rename(s.id, name))
  }

  function context(e: MouseEvent, s: Sticker) {
    e.preventDefault()
    if (!app.selection.includes(s.id)) app.select(s.id)
    ctx = { x: e.clientX, y: e.clientY }
  }

  function autofocus(el: HTMLInputElement) {
    el.focus()
    el.select()
  }
</script>

<Panel id="layers" title="Stickers ({list.length})" icon="layers" grow>
  {#snippet actions()}
    <button class="btn ghost icon small" title="Import images" onclick={() => runCommand('file.import')}><Icon name="import" size={14} /></button>
    <button class="btn ghost icon small" title="Delete selected" disabled={!app.selection.length} onclick={() => runCommand('sticker.delete')}>
      <Icon name="trash" size={14} />
    </button>
  {/snippet}

  {#if !list.length}
    <p class="muted empty">Drop image files onto the sheet, or use <b>Import</b>. Supported: {app.caps?.formats.flatMap((f) => f.extensions).join(', ')}</p>
  {/if}
  <ul>
    {#each list as s (s.id)}
      <li
        class:selected={app.selection.includes(s.id)}
        class:off={!s.onSheet}
        onclick={(e) => click(e, s)}
        oncontextmenu={(e) => context(e, s)}
        ondblclick={() => (editing = s.id)}
        role="option"
        aria-selected={app.selection.includes(s.id)}
        tabindex="-1"
        onkeydown={() => {}}
      >
        <div class="thumb">
          {#if s.status === 'ready'}
            <img src={previewURL(s.id, s.previewKey, 0.5)} alt="" draggable="false" />
          {:else if s.status === 'loading'}
            <Icon name="loader" size={14} class="spin" />
          {:else}
            <span title={s.error}><Icon name="alert" size={14} /></span>
          {/if}
        </div>
        <div class="meta">
          {#if editing === s.id}
            <input
              class="input"
              value={s.name}
              use:autofocus
              onblur={(e) => rename(s, e.currentTarget.value)}
              onkeydown={(e) => {
                if (e.key === 'Enter') rename(s, e.currentTarget.value)
                if (e.key === 'Escape') editing = null
              }}
            />
          {:else}
            <span class="name" title={s.source}>{s.name}</span>
          {/if}
          <span class="sub">
            {#if !s.onSheet}Not on sheet{:else if (app.view?.pages ?? 1) > 1}Page {app.view!.cells[s.cell].page + 1} · #{s.cell + 1}{:else}#{s.cell + 1}{/if}
            {#if s.adjustments.length}· {s.adjustments.length} adj.{/if}
            {#if s.merge}· mail merge template{/if}
            {#if s.status === 'error'}<span class="err">· {s.error}</span>{/if}
            {#if s.warning}<span class="warn" title={s.warning}>· partly imported</span>{/if}
          </span>
        </div>
        {#if s.onSheet && s.dpiWarning}
          <span class="dpi" class:very={s.dpiWarning === 'very-low'} title={dpiLabel(s)}>
            <Icon name="alert" size={11} />{s.effectiveDpi} DPI
          </span>
        {/if}
      </li>
    {/each}
  </ul>
</Panel>

{#if ctx}
  <Menu items={stickerContextMenu} x={ctx.x} y={ctx.y} onclose={() => (ctx = null)} />
{/if}

<style>
  ul {
    list-style: none;
    margin: -10px;
    padding: 0;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 44px;
    padding: 0 10px;
    border-bottom: 1px solid var(--border);
    cursor: default;
  }
  li:hover {
    background: var(--bg-hover);
  }
  li.selected {
    background: var(--accent-soft);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  li.off .name {
    color: var(--text-dim);
    font-style: italic;
  }
  .thumb {
    flex: none;
    width: 32px;
    height: 32px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 3px;
    background: repeating-conic-gradient(#8884 0 25%, transparent 0 50%) 0 0 / 8px 8px;
    color: var(--text-dim);
    overflow: hidden;
  }
  .thumb img {
    max-width: 100%;
    max-height: 100%;
  }
  .meta {
    display: flex;
    flex-direction: column;
    min-width: 0;
    flex: 1;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sub {
    font-size: 11px;
    color: var(--text-faint);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .err {
    color: var(--danger);
  }
  .warn {
    color: var(--warning);
  }
  .dpi {
    flex: none;
    display: flex;
    align-items: center;
    gap: 3px;
    padding: 1px 5px;
    border: 1px solid var(--warning);
    border-radius: 3px;
    color: var(--warning);
    font-size: 10px;
    font-weight: 600;
    white-space: nowrap;
  }
  .dpi.very {
    border-color: var(--danger);
    color: var(--danger);
  }
  .meta .input {
    height: 20px;
  }
  .empty {
    line-height: 1.5;
    margin: 0;
  }
</style>
