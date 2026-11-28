<!-- Printer alignment, inside the Print dialog: print a test page, then enter
     how far off it printed. Go turns that into the printer's Shift right /
     Shift down offsets (printing.Correct) and saves them for that printer. -->
<script lang="ts">
  import { api } from '../lib/api'
  import { parseMeasure } from '../lib/printAlign.svelte'
  import { app } from '../lib/state.svelte'
  import type { Values } from '../lib/types'
  import { formatLength } from '../lib/units'
  import Icon from './Icon.svelte'

  let {
    printer,
    values,
    direct,
    paper,
    expanded = $bindable(false),
    onapplied,
  }: {
    /** Selected printer; '' when printing through the PDF viewer. */
    printer: string
    values: Values
    /** Whether the test page can go straight to the printer. */
    direct: boolean
    paper: string
    expanded?: boolean
    onapplied: (v: Values) => void
  } = $props()

  const PT_PER = { mm: 72 / 25.4, in: 72 } as const
  type MeasureUnit = keyof typeof PT_PER

  let unit = $state<MeasureUnit>(app.unit.id === 'in' ? 'in' : 'mm')
  let hText = $state('')
  let vText = $state('')
  let hDir = $state<1 | -1>(1) // 1 = too far right
  let vDir = $state<1 | -1>(1) // 1 = too low
  let working = $state<'test' | 'apply' | null>(null)
  let panel = $state<HTMLElement>()

  // Bring the measurement fields into view when the panel opens.
  $effect(() => {
    if (expanded && panel) panel.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  })

  const label = (name: string) => name.replaceAll('_', ' ')
  let target = $derived(printer ? label(printer) : 'the PDF viewer')

  let h = $derived(parseMeasure(hText))
  let v = $derived(parseMeasure(vText))
  let valid = $derived(!Number.isNaN(h) && !Number.isNaN(v) && (h !== 0 || v !== 0))
  let right = $derived(hDir * (h || 0) * PT_PER[unit])
  let down = $derived(vDir * (v || 0) * PT_PER[unit])
  let oldX = $derived(Number(values.offsetX ?? 0) || 0)
  let oldY = $derived(Number(values.offsetY ?? 0) || 0)
  // Preview only; Go computes (and range-checks) the saved values.
  let preview = $derived(
    `Shift right ${formatLength(oldX, app.unit)} → ${formatLength(oldX - right, app.unit)}, ` +
      `Shift down ${formatLength(oldY, app.unit)} → ${formatLength(oldY - down, app.unit)}`,
  )

  async function testPage() {
    working = 'test'
    try {
      const v = $state.snapshot(values)
      if (direct) {
        const res = await api.printTestPage(printer, v)
        app.toast(`Test page sent to ${target}${res.job ? ` (job ${res.job})` : ''}`, 'success')
      } else {
        await api.openTestPage(printer, v)
        app.toast('Opened the test page. Print it at "Actual size" / 100% scale.', 'success')
      }
      expanded = true
    } catch (e) {
      app.error(e)
    } finally {
      working = null
    }
  }

  async function apply() {
    if (!valid) return
    working = 'apply'
    try {
      const out = await api.correctAlignment(printer, $state.snapshot(values), right, down)
      onapplied(out)
      hText = vText = ''
      expanded = false
      app.toast(`Alignment saved for ${target}. Print the test page again to check: the creases should land on 0.`, 'success')
    } catch (e) {
      app.error(e)
    } finally {
      working = null
    }
  }
</script>

<div class="actions">
  <button class="btn small" onclick={testPage} disabled={!!working} title="A one-page PDF on {paper} paper, printed with the shift above">
    {#if working === 'test'}<Icon name="loader" size={13} class="spin" />{:else}<Icon
        name={direct ? 'printer' : 'external'}
        size={13}
      />{/if}
    {direct ? 'Print Test Page' : 'Open Test Page'}
  </button>
  <button class="btn small" class:active={expanded} onclick={() => (expanded = !expanded)} aria-expanded={expanded}>
    <Icon name={expanded ? 'chevron-up' : 'chevron-down'} size={13} />Enter Measurements
  </button>
</div>

{#if expanded}
  <div class="panel" bind:this={panel} role="group" aria-label="Enter alignment measurements">
    <ol>
      <li>
        {direct ? 'Print' : 'Open and print'} the test page on plain {paper} paper. It is printed with the shift shown
        above, like your sheets.
      </li>
      <li>
        Fold it exactly in half, <b>left edge onto right edge</b>, and crease it. The crease is the paper's true
        center: read where it crosses the horizontal scale, and the words beside the scale tell you which way the print
        is off. Then fold <b>top edge onto bottom edge</b> and read the vertical scale.
        <span class="muted">With a ruler instead: each corner cross should be 1 in (25.4 mm) from the nearby edges, or
          ½ in on small paper. More from the left edge = too far right; more from the top = too low.</span>
      </li>
      <li>Enter what you read{printer ? ` for ${target}` : ''}:</li>
    </ol>
    <div class="grid">
      <span class="lab">Horizontal</span>
      <input class="input num" inputmode="decimal" placeholder="0" bind:value={hText} aria-label="Horizontal distance" />
      <span class="unit">{unit}</span>
      <div class="seg" role="radiogroup" aria-label="Horizontal direction">
        <button role="radio" aria-checked={hDir === 1} class:on={hDir === 1} onclick={() => (hDir = 1)}>too far right</button>
        <button role="radio" aria-checked={hDir === -1} class:on={hDir === -1} onclick={() => (hDir = -1)}>too far left</button>
      </div>
      <span class="lab">Vertical</span>
      <input class="input num" inputmode="decimal" placeholder="0" bind:value={vText} aria-label="Vertical distance" />
      <span class="unit">{unit}</span>
      <div class="seg" role="radiogroup" aria-label="Vertical direction">
        <button role="radio" aria-checked={vDir === 1} class:on={vDir === 1} onclick={() => (vDir = 1)}>too low</button>
        <button role="radio" aria-checked={vDir === -1} class:on={vDir === -1} onclick={() => (vDir = -1)}>too high</button>
      </div>
      <span class="lab">Units</span>
      <div class="seg units" role="radiogroup" aria-label="Measurement units">
        <button role="radio" aria-checked={unit === 'mm'} class:on={unit === 'mm'} onclick={() => (unit = 'mm')}>mm</button>
        <button role="radio" aria-checked={unit === 'in'} class:on={unit === 'in'} onclick={() => (unit = 'in')}>in</button>
      </div>
    </div>
    {#if Number.isNaN(h) || Number.isNaN(v)}
      <p class="msg error">Enter distances as numbers, like 1.5 or 3/32.</p>
    {:else if valid}
      <p class="msg">{preview}</p>
    {/if}
    <div class="foot">
      <button class="btn small primary" onclick={apply} disabled={!valid || !!working}>
        {#if working === 'apply'}<Icon name="loader" size={13} class="spin" />{:else}<Icon name="check" size={13} />{/if}
        Apply to {printer ? target : 'these options'}
      </button>
    </div>
  </div>
{/if}

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 8px;
  }
  .btn.active {
    border-color: var(--accent);
  }
  .panel {
    margin-top: 8px;
    padding: 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-input);
    font-size: 12px;
    line-height: 1.45;
  }
  ol {
    margin: 0 0 8px;
    padding-left: 18px;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  ol .muted {
    display: block;
    margin-top: 3px;
    font-size: 11px;
  }
  .grid {
    display: grid;
    grid-template-columns: auto 64px auto 1fr;
    align-items: center;
    gap: 6px 6px;
  }
  .lab {
    color: var(--text-dim);
  }
  .num {
    width: 64px;
    text-align: right;
  }
  .unit {
    color: var(--text-faint);
    min-width: 16px;
  }
  .seg {
    display: inline-flex;
    justify-self: start;
    border: 1px solid var(--border-strong);
    border-radius: 5px;
    overflow: hidden;
  }
  .seg.units {
    grid-column: 2 / span 3;
  }
  .seg button {
    padding: 3px 8px;
    border: 0;
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
    font-size: 12px;
  }
  .seg button + button {
    border-left: 1px solid var(--border-strong);
  }
  .seg button.on {
    background: var(--accent-soft);
    color: var(--text);
  }
  .msg {
    margin: 8px 0 0;
    color: var(--text-dim);
    font-size: 11px;
  }
  .msg.error {
    color: var(--danger);
  }
  .foot {
    display: flex;
    justify-content: flex-end;
    margin-top: 8px;
  }
</style>
