<!-- Double-buffered preview: keeps showing the previous render until the new
     one has loaded, so slider drags don't flicker. -->
<script lang="ts">
  let { src, alt = '' }: { src: string; alt?: string } = $props()
  let shown = $state('')
  let failed = $state(false)

  $effect(() => {
    const next = src
    const img = new Image()
    img.onload = () => {
      if (src === next) {
        shown = next
        failed = false
      }
    }
    img.onerror = () => {
      if (src === next) failed = true
    }
    img.src = next
    return () => {
      img.onload = img.onerror = null
    }
  })
</script>

{#if shown}
  <img src={shown} {alt} draggable="false" class:failed />
{/if}

<style>
  img {
    display: block;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
  img.failed {
    opacity: 0.4;
  }
</style>
