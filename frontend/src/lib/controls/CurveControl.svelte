<!-- Tone curve editor. Click to add a point, drag to move it, drag a point
     off the graph or double-click it to remove it. The drawn curve uses
     the same monotone cubic as the Go renderer (adjust/curves.go). -->
<script lang="ts">
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  type Pt = [number, number]
  let { spec, value, onchange }: ControlProps = $props()

  const SIZE = 240
  let pts = $derived(normalize(value))
  let color = $derived(spec.unit || 'var(--text)')
  let svg: SVGSVGElement
  let active = $state<number | null>(null)

  function normalize(v: unknown): Pt[] {
    const arr = Array.isArray(v) ? (v as unknown[]) : []
    const out = arr
      .filter((p): p is [number, number] => Array.isArray(p) && p.length === 2)
      .map(([x, y]) => [clamp(+x), clamp(+y)] as Pt)
      .sort((a, b) => a[0] - b[0])
    return out.length >= 2 ? out : [[0, 0], [1, 1]]
  }

  function clamp(v: number) {
    return Math.min(1, Math.max(0, v || 0))
  }

  // Fritsch–Carlson monotone cubic, mirroring the Go implementation.
  function curveFn(p: Pt[]): (x: number) => number {
    const n = p.length
    const xs = p.map((q) => q[0])
    const ys = p.map((q) => q[1])
    const d = xs.slice(0, -1).map((x, i) => (xs[i + 1] - x > 0 ? (ys[i + 1] - ys[i]) / (xs[i + 1] - x) : 0))
    const m = new Array(n).fill(0)
    m[0] = d[0]
    m[n - 1] = d[n - 2]
    for (let i = 1; i < n - 1; i++) m[i] = d[i - 1] * d[i] <= 0 ? 0 : (d[i - 1] + d[i]) / 2
    for (let i = 0; i < n - 1; i++) {
      if (d[i] === 0) {
        m[i] = m[i + 1] = 0
        continue
      }
      const a = m[i] / d[i]
      const b = m[i + 1] / d[i]
      const s = a * a + b * b
      if (s > 9) {
        const t = 3 / Math.sqrt(s)
        m[i] = t * a * d[i]
        m[i + 1] = t * b * d[i]
      }
    }
    return (x) => {
      if (x <= xs[0]) return ys[0]
      if (x >= xs[n - 1]) return ys[n - 1]
      let i = 0
      while (i < n - 2 && x > xs[i + 1]) i++
      const h = xs[i + 1] - xs[i]
      if (h <= 0) return ys[i]
      const t = (x - xs[i]) / h
      const t2 = t * t
      const t3 = t2 * t
      return (2 * t3 - 3 * t2 + 1) * ys[i] + (t3 - 2 * t2 + t) * h * m[i] + (-2 * t3 + 3 * t2) * ys[i + 1] + (t3 - t2) * h * m[i + 1]
    }
  }

  let path = $derived.by(() => {
    const f = curveFn(pts)
    let s = ''
    for (let i = 0; i <= 64; i++) {
      const x = i / 64
      s += `${i ? 'L' : 'M'}${x * SIZE},${(1 - Math.min(1, Math.max(0, f(x)))) * SIZE}`
    }
    return s
  })

  function toUnit(e: PointerEvent): Pt {
    const r = svg.getBoundingClientRect()
    return [(e.clientX - r.left) / r.width, 1 - (e.clientY - r.top) / r.height]
  }

  function emit(p: Pt[], continuous: boolean) {
    onchange(p.map(([x, y]) => [+x.toFixed(4), +y.toFixed(4)]), continuous)
  }

  // `from` is the point list to drag within (a just-added point isn't in
  // `pts` yet, because the new value round-trips through the app state).
  function startDrag(e: PointerEvent, index: number, from: Pt[] = pts) {
    e.preventDefault()
    e.stopPropagation()
    let work = from.map((p) => [...p] as Pt)
    active = index
    const last = work.length - 1
    let removed = false
    const move = (ev: PointerEvent) => {
      const [ux, uy] = toUnit(ev)
      const outside = ux < -0.15 || ux > 1.15 || uy < -0.15 || uy > 1.15
      // Interior points can be dragged off to delete them.
      if (outside && index > 0 && index < last) {
        if (!removed) {
          removed = true
          emit(work.filter((_, i) => i !== index), true)
        }
        return
      }
      removed = false
      const lo = index === 0 ? 0 : work[index - 1][0] + 0.01
      const hi = index === last ? 1 : work[index + 1][0] - 0.01
      work[index] = [Math.min(hi, Math.max(lo, ux)), clamp(uy)]
      emit(work, true)
    }
    const up = () => {
      active = null
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }

  function addPoint(e: PointerEvent) {
    if (pts.length >= 16) return
    const [ux, uy] = toUnit(e)
    if (pts.some((p) => Math.abs(p[0] - ux) < 0.02)) return
    const added: Pt = [clamp(ux), clamp(uy)]
    const next = [...pts, added].sort((a, b) => a[0] - b[0])
    emit(next, true)
    startDrag(e, next.indexOf(added), next)
  }

  function remove(i: number) {
    if (i > 0 && i < pts.length - 1) emit(pts.filter((_, j) => j !== i), false)
  }
</script>

<Field label={spec.label} help="Click to add a point · drag off or double-click to remove · double-click the label to reset" onreset={() => onchange(spec.default, false)}>
  <svg bind:this={svg} viewBox="-6 -6 {SIZE + 12} {SIZE + 12}" class="curve" onpointerdown={addPoint} role="application" aria-label={spec.label}>
    <rect x="0" y="0" width={SIZE} height={SIZE} class="bg" />
    {#each [1, 2, 3] as q (q)}
      <line x1={(q * SIZE) / 4} y1="0" x2={(q * SIZE) / 4} y2={SIZE} class="grid" />
      <line x1="0" y1={(q * SIZE) / 4} x2={SIZE} y2={(q * SIZE) / 4} class="grid" />
    {/each}
    <line x1="0" y1={SIZE} x2={SIZE} y2="0" class="base" />
    <path d={path} style="stroke:{color}" class="line" />
    {#each pts as p, i (i)}
      <circle
        cx={p[0] * SIZE}
        cy={(1 - p[1]) * SIZE}
        r="5"
        class="pt"
        class:active={active === i}
        style="stroke:{color}"
        onpointerdown={(e) => startDrag(e, i)}
        ondblclick={() => remove(i)}
        role="slider"
        aria-valuenow={Math.round(p[1] * 255)}
        tabindex="-1"
      />
    {/each}
  </svg>
</Field>

<style>
  .curve {
    width: 100%;
    aspect-ratio: 1;
    touch-action: none;
    cursor: crosshair;
  }
  .bg {
    fill: var(--bg-input);
    stroke: var(--border);
  }
  .grid {
    stroke: var(--border);
    stroke-width: 0.6;
  }
  .base {
    stroke: var(--text-faint);
    stroke-dasharray: 3 3;
    stroke-width: 0.8;
  }
  .line {
    fill: none;
    stroke-width: 2;
  }
  .pt {
    fill: var(--bg-panel);
    stroke-width: 2;
    cursor: grab;
  }
  .pt.active,
  .pt:hover {
    fill: var(--accent);
  }
</style>
