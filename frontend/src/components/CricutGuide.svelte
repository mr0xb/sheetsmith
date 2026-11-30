<!-- Cricut Print Then Cut area, drawn over each page while the last-used
     export format is Cricut Print Then Cut. The area and
     the fit check come from Go (export.CricutGuideArea); the result is
     shared through lib/cricut.svelte.ts so the Export dialog can warn. -->
<script lang="ts">
  import { call } from '../lib/api'
  import { CRICUT_EXPORTER, cricut, cricutSize, type CricutGuide } from '../lib/cricut.svelte'
  import { app } from '../lib/state.svelte'

  let { z, left, top }: { z: number; left: number; top: (page: number) => number } = $props()

  let values = $derived(app.prefs.exportValues[CRICUT_EXPORTER])
  let active = $derived(app.prefs.lastExporter === CRICUT_EXPORTER)
  let legacy = $derived(values?.cricutArea === 'legacy')
  let guide = $derived(cricut.guide)

  $effect(() => {
    const v = app.view // re-check whenever the sheet changes
    const l = legacy
    if (!active || !v) {
      cricut.guide = null
      return
    }
    let stale = false
    call<CricutGuide>('CricutGuide', l)
      .then((g) => {
        if (!stale) Object.assign(cricut, { guide: g, legacy: l })
      })
      .catch(() => {
        if (!stale) cricut.guide = null
      })
    return () => (stale = true)
  })
</script>

{#if active && guide}
  {#if !guide.supported}
    {#each { length: app.view?.pages ?? 1 } as _, p (p)}
      <div class="note bad" style="left:{left}px; top:{top(p) + 6}px">
        Cricut Print Then Cut needs {legacy ? 'Letter or A4' : 'Letter, A4, Legal, Tabloid or A3'} paper
      </div>
    {/each}
  {:else}
    {#each guide.pages as pg, p (p)}
      <div
        class="area"
        class:bad={!pg.fits}
        style="left:{left + pg.area.x * z}px; top:{top(p) + pg.area.y * z}px; width:{pg.area.w * z}px; height:{pg.area.h * z}px"
      >
        <span>
          {#if pg.fits}
            Cricut Print Then Cut · {cricutSize(guide)}
          {:else}
            Stickers don't fit Cricut's {cricutSize(guide)} Print Then Cut area
          {/if}
        </span>
      </div>
    {/each}
  {/if}
{/if}

<style>
  .area {
    position: absolute;
    z-index: 4;
    border: 1.5px dashed var(--success);
    pointer-events: none;
  }
  .area.bad {
    border-color: var(--danger);
  }
  .area span {
    left: 4px;
    top: 4px;
  }
  .area span,
  .note {
    position: absolute;
    max-width: calc(100% - 8px);
    overflow: hidden;
    padding: 1px 6px;
    border-radius: 3px;
    background: var(--success);
    color: #fff;
    font-size: 10px;
    line-height: 16px;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .area.bad span,
  .note.bad {
    background: var(--danger);
  }
  .note {
    z-index: 4;
    margin-left: 6px;
    pointer-events: none;
  }
</style>
