<!-- The document view: pasteboard, pages, cells and sticker previews.
     Zoom (Ctrl+wheel), pan (hand tool / Space / middle mouse), selection,
     drag to swap (grid layouts) or move (free placement), resize handles
     (item layouts), right-click menus and OS file drops. -->
<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { OnFileDrop, OnFileDropOff } from '../../wailsjs/runtime/runtime'
  import { api, previewURL } from '../lib/api'
  import { stickerContextMenu } from '../lib/commands'
  import { app } from '../lib/state.svelte'
  import type { Cell, Sticker } from '../lib/types'
  import CricutGuide from './CricutGuide.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  import StickerImage from './StickerImage.svelte'
  import { textUI } from '../lib/text.svelte'

  const PAD = 64
  const GAP = 48 // between pages, screen px
  const SCALES = [0.5, 0.75, 1, 1.5, 2, 3, 4, 6]

  let scroller: HTMLDivElement
  let vw = $state(0)
  let vh = $state(0)
  let spaceHeld = $state(false)
  let panning = $state(false)
  let drag = $state<{ id: string; x: number; y: number; target: number | null; started: boolean } | null>(null)
  let move = $state<{ id: string; dx: number; dy: number } | null>(null) // free placement drag
  let dropCell = $state<number | null>(null)
  let ctx = $state<{ x: number; y: number } | null>(null)

  let view = $derived(app.view)
  let z = $derived(app.zoom)
  let pageW = $derived(view?.pageW ?? 612)
  let pageH = $derived(view?.pageH ?? 792)
  let pages = $derived(view?.pages ?? 1)
  let arrange = $derived(view?.arrange ?? '')
  let contentW = $derived(Math.max(vw, pageW * z + PAD * 2))
  let contentH = $derived(Math.max(vh, pages * pageH * z + (pages - 1) * GAP + PAD * 2))
  let pageLeft = $derived((contentW - pageW * z) / 2)
  let pagesTop = $derived(Math.max(PAD, (contentH - (pages * pageH * z + (pages - 1) * GAP)) / 2))
  let scale = $derived(SCALES.find((s) => s >= z * devicePixelRatio) ?? SCALES.at(-1)!)
  let byCell = $derived(new Map((view?.stickers ?? []).filter((s) => s.onSheet).map((s) => [s.cell, s])))
  let cellsByPage = $derived.by(() => {
    const out: Cell[][] = Array.from({ length: pages }, () => [])
    for (const c of view?.cells ?? []) out[c.page]?.push(c)
    return out
  })
  let handMode = $derived(app.tool === 'hand' || spaceHeld)

  // Die-cut cut lines, traced by Go (same code as export), keyed by preview key.
  let cutPaths = $state<Record<string, string>>({})
  $effect(() => {
    for (const s of view?.stickers ?? []) {
      if (!s.transform.dieCut || s.status !== 'ready') continue
      const key = `${s.id}|${s.previewKey}|${view?.cells[s.cell]?.rect.x},${view?.cells[s.cell]?.rect.y}`
      if (key in cutPaths) continue
      cutPaths[key] = ''
      fetch(`/cut/${encodeURIComponent(s.id)}?k=${encodeURIComponent(key)}`)
        .then((r) => (r.ok ? r.text() : ''))
        .then((d) => (cutPaths[key] = d))
        .catch(() => {})
    }
  })
  const cutFor = (s: Sticker) => cutPaths[`${s.id}|${s.previewKey}|${view?.cells[s.cell]?.rect.x},${view?.cells[s.cell]?.rect.y}`]

  const pageTop = (p: number) => pagesTop + p * (pageH * z + GAP)

  function fit() {
    if (!vw || !vh) return
    app.setZoom(Math.min((vw - PAD * 2) / pageW, (vh - PAD * 2) / pageH))
  }

  let lastFit = ''
  $effect(() => {
    const key = `${app.fitRequest}|${pageW}x${pageH}|${vw > 0}`
    if (vw > 0 && key !== lastFit) {
      lastFit = key
      fit()
    }
  })

  async function onwheel(e: WheelEvent) {
    if (!(e.ctrlKey || e.metaKey)) return
    e.preventDefault()
    const r = scroller.getBoundingClientRect()
    const mx = e.clientX - r.left
    const my = e.clientY - r.top
    const px = (scroller.scrollLeft + mx - pageLeft) / z
    const py = (scroller.scrollTop + my - pagesTop) / z
    app.setZoom(z * Math.exp(-e.deltaY * 0.0015))
    await tick()
    scroller.scrollLeft = pageLeft + px * app.zoom - mx
    scroller.scrollTop = pagesTop + py * app.zoom - my
  }

  // ---- panning ----
  function startPan(e: PointerEvent) {
    panning = true
    const sx = e.clientX + scroller.scrollLeft
    const sy = e.clientY + scroller.scrollTop
    const mv = (ev: PointerEvent) => {
      scroller.scrollLeft = sx - ev.clientX
      scroller.scrollTop = sy - ev.clientY
    }
    const up = () => {
      panning = false
      window.removeEventListener('pointermove', mv)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', mv)
    window.addEventListener('pointerup', up)
  }

  function onBackgroundDown(e: PointerEvent) {
    if (e.button === 1 || (e.button === 0 && handMode)) {
      e.preventDefault()
      startPan(e)
    } else if (e.button === 0 && (e.target === e.currentTarget || (e.target as HTMLElement).dataset.bg)) {
      app.select(null)
    }
  }

  // ---- cells ----
  function cellAt(x: number, y: number): number | null {
    const el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-cell]')
    return el ? Number(el.dataset.cell) : null
  }

  // ---- current page (where pasted / duplicated stickers go) ----
  // Scrolling makes the page in the middle of the view current; clicking a
  // page makes that one current (when they all fit, nothing scrolls).
  function onscroll() {
    const mid = (scroller.scrollTop + vh / 2 - pagesTop + GAP / 2) / (pageH * z + GAP)
    app.currentPage = Math.max(0, Math.min(pages - 1, Math.floor(mid)))
  }

  function onPointerDownCapture(e: PointerEvent) {
    const hit = pageAt(e.clientX, e.clientY)
    if (hit) app.currentPage = hit.page
  }

  function pageAt(x: number, y: number): { page: number; rect: DOMRect } | null {
    for (const el of document.querySelectorAll<HTMLElement>('[data-page]')) {
      const r = el.getBoundingClientRect()
      if (x >= r.left && x <= r.right && y >= r.top && y <= r.bottom) return { page: Number(el.dataset.page), rect: r }
    }
    return null
  }

  function onCellDown(e: PointerEvent, cell: Cell, s: Sticker | undefined) {
    if (e.button === 1 || handMode) return
    if (e.button !== 0) return
    e.stopPropagation()
    if (!s) return
    const mode = e.shiftKey ? 'add' : e.ctrlKey || e.metaKey ? 'toggle' : app.selection.includes(s.id) ? null : 'replace'
    if (mode) app.select(s.id, mode)
    else app.primaryId = s.id

    const sx = e.clientX
    const sy = e.clientY
    let started = false
    if (arrange === 'free') {
      // Move freely; commit the new position on release.
      const grabX = (sx - (e.currentTarget as HTMLElement).getBoundingClientRect().left) / z
      const grabY = (sy - (e.currentTarget as HTMLElement).getBoundingClientRect().top) / z
      const mv = (ev: PointerEvent) => {
        if (!started && Math.hypot(ev.clientX - sx, ev.clientY - sy) < 4) return
        started = true
        move = { id: s.id, dx: ev.clientX - sx, dy: ev.clientY - sy }
      }
      const up = (ev: PointerEvent) => {
        window.removeEventListener('pointermove', mv)
        window.removeEventListener('pointerup', up)
        move = null
        if (!started) return
        const target = pageAt(ev.clientX, ev.clientY) ?? { page: cell.page, rect: null }
        if (target.rect) {
          app.setStickerPos(s.id, (ev.clientX - target.rect.left) / z - grabX, (ev.clientY - target.rect.top) / z - grabY, target.page)
        } else {
          app.setStickerPos(s.id, cell.rect.x + (ev.clientX - sx) / z, cell.rect.y + (ev.clientY - sy) / z, cell.page)
        }
      }
      window.addEventListener('pointermove', mv)
      window.addEventListener('pointerup', up)
      return
    }

    drag = { id: s.id, x: sx, y: sy, target: null, started: false }
    const mv = (ev: PointerEvent) => {
      if (!drag) return
      if (!drag.started && Math.hypot(ev.clientX - sx, ev.clientY - sy) < 5) return
      drag.started = true
      drag.x = ev.clientX
      drag.y = ev.clientY
      drag.target = cellAt(ev.clientX, ev.clientY)
    }
    const up = () => {
      window.removeEventListener('pointermove', mv)
      window.removeEventListener('pointerup', up)
      const d = drag
      drag = null
      if (d?.started && d.target !== null && d.target !== cell.index) {
        app.act(() => api.moveSticker(d.id, d.target!))
      }
    }
    window.addEventListener('pointermove', mv)
    window.addEventListener('pointerup', up)
  }

  // Resize handle (item layouts): keeps the aspect ratio. Sizes are the
  // sticker's own, so a cell auto-pack turned swaps its footprint's sides.
  function startResize(e: PointerEvent, cell: Cell, s: Sticker) {
    e.preventDefault()
    e.stopPropagation()
    const sx = e.clientX
    const w0 = cell.rect.w
    const aspect = cell.rect.w / cell.rect.h
    const turned = !!cell.rotated
    const mv = (ev: PointerEvent) => {
      const w = Math.max(18, w0 + (ev.clientX - sx) / z)
      if (turned) app.setStickerSize(s.id, w / aspect, w, true)
      else app.setStickerSize(s.id, w, w / aspect, true)
    }
    const up = () => {
      window.removeEventListener('pointermove', mv)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', mv)
    window.addEventListener('pointerup', up)
  }

  function onCellClick(cell: Cell, s: Sticker | undefined) {
    if (!s && !handMode) app.importFiles(cell.index)
  }

  function onContext(e: MouseEvent, s: Sticker | undefined) {
    e.preventDefault()
    if (!s) return
    if (!app.selection.includes(s.id)) app.select(s.id)
    ctx = { x: e.clientX, y: e.clientY }
  }

  function radius(c: Cell): string {
    if (c.shape === 'ellipse') return '50%'
    if (c.shape === 'rounded') return `${c.radius * z}px`
    return '0'
  }

  // SVG outline for a cell, in page points.
  function outline(c: Cell, grow = 0): { tag: 'rect' | 'ellipse' | 'polygon'; attrs: Record<string, string | number> } {
    const r = c.rect
    if (c.shape === 'ellipse') return { tag: 'ellipse', attrs: { cx: r.x + r.w / 2, cy: r.y + r.h / 2, rx: r.w / 2 + grow, ry: r.h / 2 + grow } }
    if (c.shape === 'hexagon' && c.points) return { tag: 'polygon', attrs: { points: c.points.map((p) => p.join(',')).join(' ') } }
    const rx = c.shape === 'rounded' ? c.radius + grow : 0
    return { tag: 'rect', attrs: { x: r.x - grow, y: r.y - grow, width: r.w + 2 * grow, height: r.h + 2 * grow, rx } }
  }

  onMount(() => {
    const kd = (e: KeyboardEvent) => {
      if (e.code === 'Space' && !(e.target as HTMLElement).closest('input,textarea,select')) {
        spaceHeld = true
        e.preventDefault()
      }
    }
    const ku = (e: KeyboardEvent) => e.code === 'Space' && (spaceHeld = false)
    window.addEventListener('keydown', kd)
    window.addEventListener('keyup', ku)

    OnFileDrop((x, y, paths) => {
      dropCell = null
      app.importFiles(cellAt(x, y) ?? -1, paths)
    }, false)
    const over = (e: DragEvent) => {
      e.preventDefault()
      dropCell = cellAt(e.clientX, e.clientY)
    }
    const leave = () => (dropCell = null)
    window.addEventListener('dragover', over)
    window.addEventListener('dragleave', leave)
    window.addEventListener('drop', leave)
    return () => {
      window.removeEventListener('keydown', kd)
      window.removeEventListener('keyup', ku)
      window.removeEventListener('dragover', over)
      window.removeEventListener('dragleave', leave)
      window.removeEventListener('drop', leave)
      OnFileDropOff()
    }
  })
</script>

<div
  class="scroller"
  class:hand={handMode}
  class:panning
  bind:this={scroller}
  bind:clientWidth={vw}
  bind:clientHeight={vh}
  {onwheel}
  {onscroll}
  onpointerdown={onBackgroundDown}
  onpointerdowncapture={onPointerDownCapture}
  role="application"
>
  <div class="content" style="width:{contentW}px; height:{contentH}px" data-bg="1">
    {#if view}
      {#each cellsByPage as cells, p (p)}
        <div
          class="page-label"
          class:current={pages > 1 && p === app.activePage}
          style="left:{pageLeft}px; top:{pageTop(p) - 22}px; width:{pageW * z}px"
          data-bg="1"
          title={pages > 1 && p === app.activePage ? 'Current page: pasted and duplicated stickers go here' : undefined}
        >
          <span>Page {p + 1} of {pages}</span>
          {#if pages > 1}
            <button class="btn ghost icon small" title="Remove page {p + 1}" onclick={() => app.act(() => api.removePage(p))}>
              <Icon name="trash" size={12} />
            </button>
          {/if}
        </div>
        <div
          class="page"
          style="left:{pageLeft}px; top:{pageTop(p)}px; width:{pageW * z}px; height:{pageH * z}px; background:{view.page.background}"
          data-bg="1"
          data-page={p}
        >
          {#each cells as cell (cell.index)}
            {@const s = byCell.get(cell.index)}
            {@const b = cell.bleed * z}
            {@const moving = move && s?.id === move.id}
            <div
              class="cell"
              class:empty={!s}
              class:rounded-hover={cell.shape !== 'hexagon'}
              class:dragging={drag?.started && s?.id === drag.id}
              class:moving
              data-cell={cell.index}
              style="left:{cell.rect.x * z}px; top:{cell.rect.y * z}px; width:{cell.rect.w * z}px; height:{cell.rect.h * z}px; --r:{radius(cell)}; {moving ? `transform: translate(${move!.dx}px, ${move!.dy}px)` : ''}"
              onpointerdown={(e) => onCellDown(e, cell, s)}
              onclick={() => onCellClick(cell, s)}
              ondblclick={() => s?.text && textUI.focus()}
              oncontextmenu={(e) => onContext(e, s)}
              role="button"
              tabindex="-1"
              onkeydown={() => {}}
              title={s ? (cell.rotated ? `${s.name} (turned 90° to fit)` : s.name) : 'Click to import into this cell, or drop files here'}
            >
              {#if s}
                <div class="art" style="inset:{-b}px">
                  {#if s.status === 'ready'}
                    <StickerImage src={previewURL(s.id, s.previewKey, scale)} alt={s.name} />
                  {:else if s.status === 'loading'}
                    <div class="state"><Icon name="loader" size={20} class="spin" /></div>
                  {:else}
                    <div class="state error" title={s.error}><Icon name="alert" size={20} /><span>{s.error}</span></div>
                  {/if}
                </div>
                {#if s.warning}
                  <div class="warn" title={s.warning}><Icon name="alert" size={12} /></div>
                {/if}
                {#if arrange && s.id === app.primaryId && !moving}
                  <!-- svelte-ignore a11y_no_static_element_interactions -->
                  <div class="resize" title="Drag to resize" onpointerdown={(e) => startResize(e, cell, s)}></div>
                {/if}
              {:else if z * Math.min(cell.rect.w, cell.rect.h) > 28}
                <div class="add"><Icon name="plus" size={Math.min(28, Math.max(14, cell.rect.w * z * 0.2))} /></div>
              {/if}
            </div>
          {/each}

          <!-- Outlines: empty slots, cut lines over bleed, selection, drop targets. -->
          <svg class="overlay" viewBox="0 0 {pageW} {pageH}" preserveAspectRatio="none">
            {#each cells as cell (cell.index)}
              {@const s = byCell.get(cell.index)}
              {@const o = outline(cell)}
              {@const cls = !s
                ? 'empty'
                : app.selection.includes(s.id)
                  ? 'selected'
                  : cell.bleed > 0
                    ? 'cut'
                    : ''}
              {@const target = (drag?.started && drag.target === cell.index) || dropCell === cell.index}
              {#if s?.transform.dieCut && cutFor(s)}
                <path d={cutFor(s)} class="diecut" vector-effect="non-scaling-stroke" />
                {#if cls === 'selected' || target}
                  <svelte:element this={o.tag} {...o.attrs} class="{cls} {target ? 'target' : ''} faint" vector-effect="non-scaling-stroke" />
                {/if}
              {:else if cls || target}
                <svelte:element this={o.tag} {...o.attrs} class="{cls} {target ? 'target' : ''}" vector-effect="non-scaling-stroke" />
              {/if}
            {/each}
          </svg>
        </div>
      {/each}
      <CricutGuide {z} left={pageLeft} top={pageTop} />
      {#if !arrange || arrange === 'free'}
        <button class="add-page btn" style="left:{pageLeft + (pageW * z) / 2 - 60}px; top:{pageTop(pages - 1) + pageH * z + 14}px" onclick={() => app.act(api.addPage)}>
          <Icon name="plus" size={14} />Add page
        </button>
      {/if}
    {/if}
  </div>
</div>

{#if drag?.started}
  {@const s = view?.stickers.find((x) => x.id === drag?.id)}
  {#if s}
    <div class="drag-ghost" style="left:{drag.x}px; top:{drag.y}px">
      <img src={previewURL(s.id, s.previewKey, 0.5)} alt="" />
    </div>
  {/if}
{/if}

{#if ctx}
  <Menu items={stickerContextMenu} x={ctx.x} y={ctx.y} onclose={() => (ctx = null)} />
{/if}

<style>
  .scroller {
    position: relative;
    flex: 1;
    overflow: auto;
    background: var(--bg-pasteboard);
  }
  .scroller.hand {
    cursor: grab;
  }
  .scroller.panning {
    cursor: grabbing;
  }
  .content {
    position: relative;
  }
  .page {
    position: absolute;
    box-shadow: var(--page-shadow);
  }
  .page-label {
    position: absolute;
    display: flex;
    align-items: center;
    gap: 4px;
    height: 20px;
    font-size: 11px;
    color: var(--text-dim);
  }
  .page-label.current {
    color: var(--text);
    font-weight: 600;
  }
  .add-page {
    position: absolute;
    width: 120px;
  }
  .cell {
    position: absolute;
    cursor: pointer;
  }
  .hand .cell {
    cursor: inherit;
  }
  .cell.empty {
    background: var(--cell-empty);
    border-radius: var(--r);
  }
  .cell.empty:not(.rounded-hover) {
    background: transparent;
  }
  .cell.rounded-hover:not(.empty):hover {
    outline: 1px solid var(--accent);
    border-radius: var(--r);
  }
  .cell.dragging {
    opacity: 0.35;
  }
  .cell.moving {
    z-index: 10;
    opacity: 0.85;
    cursor: grabbing;
  }
  .art {
    position: absolute;
  }
  .overlay {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
    pointer-events: none;
  }
  .overlay :global(*) {
    fill: none;
  }
  .overlay :global(.empty) {
    stroke: var(--cell-line);
    stroke-dasharray: 4 3;
  }
  .overlay :global(.cut) {
    stroke: rgba(0, 0, 0, 0.45);
    stroke-dasharray: 3 3;
  }
  .overlay :global(.diecut) {
    stroke: #e5398f;
    stroke-dasharray: 4 3;
  }
  .overlay :global(.faint) {
    stroke-opacity: 0.5;
  }
  .overlay :global(.selected) {
    stroke: var(--accent);
    stroke-width: 2;
  }
  .overlay :global(.target) {
    stroke: var(--accent);
    stroke-width: 2;
    stroke-dasharray: 6 3;
    fill: var(--accent-soft);
  }
  .resize {
    position: absolute;
    right: -6px;
    bottom: -6px;
    width: 11px;
    height: 11px;
    background: var(--accent);
    border: 2px solid var(--accent-text);
    cursor: nwse-resize;
    z-index: 5;
  }
  .warn {
    position: absolute;
    top: 4px;
    right: 4px;
    display: flex;
    padding: 3px;
    border-radius: 50%;
    background: var(--warning);
    color: #fff;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.4);
  }
  .add {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--cell-line);
    opacity: 0;
    transition: opacity 0.1s;
  }
  .cell.empty:hover .add {
    opacity: 1;
    color: #888;
  }
  .state {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4px;
    color: #888;
    background: var(--cell-empty);
    overflow: hidden;
  }
  .state.error {
    color: var(--danger);
    padding: 6px;
    text-align: center;
    font-size: 10px;
  }
  .state.error span {
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
  }
  :global(.spin) {
    animation: spin 0.9s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .drag-ghost {
    position: fixed;
    z-index: 900;
    width: 72px;
    height: 72px;
    transform: translate(-50%, -50%);
    pointer-events: none;
    opacity: 0.85;
    filter: drop-shadow(0 4px 10px rgba(0, 0, 0, 0.5));
  }
  .drag-ghost img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
</style>
