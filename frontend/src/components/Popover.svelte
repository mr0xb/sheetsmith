<!-- A dropdown anchored to an element, rendered with fixed positioning so
     scrolling panels can't clip it. Closes on outside click or Escape. -->
<script lang="ts">
  import { onMount, type Snippet } from 'svelte'

  let { anchor, onclose, width = 220, children }: { anchor: HTMLElement; onclose: () => void; width?: number; children: Snippet } =
    $props()

  let el: HTMLDivElement
  let pos = $state({ left: 0, top: 0, maxH: 400 })

  onMount(() => {
    const r = anchor.getBoundingClientRect()
    const left = Math.max(4, Math.min(r.right - width, window.innerWidth - width - 4))
    const below = window.innerHeight - r.bottom - 8
    pos = below > 220 ? { left, top: r.bottom + 4, maxH: below } : { left, top: Math.max(4, r.top - 4 - Math.min(r.top - 8, 480)), maxH: Math.min(r.top - 8, 480) }
    const outside = (e: Event) => !el.contains(e.target as Node) && !anchor.contains(e.target as Node) && onclose()
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onclose()
    setTimeout(() => window.addEventListener('pointerdown', outside, true))
    window.addEventListener('keydown', key)
    return () => {
      window.removeEventListener('pointerdown', outside, true)
      window.removeEventListener('keydown', key)
    }
  })
</script>

<div class="popover" role="menu" bind:this={el} style="left:{pos.left}px; top:{pos.top}px; width:{width}px; max-height:{pos.maxH}px">
  {@render children()}
</div>

<style>
  .popover {
    position: fixed;
    z-index: 1000;
    overflow-y: auto;
    padding: 4px;
    background: var(--bg-menu);
    border: 1px solid var(--border);
    border-radius: 6px;
    box-shadow: var(--menu-shadow);
  }
</style>
