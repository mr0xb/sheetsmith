<!-- A physical length. Stored in points; shown in the user's unit (status bar). -->
<script lang="ts">
  import { app } from '../state.svelte'
  import { fromPt, toPt } from '../units'
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()
  let pt = $derived(Number(value ?? spec.default) || 0)
  let u = $derived(app.unit)

  function commit(v: number) {
    if (Number.isNaN(v)) return
    let p = toPt(v, u)
    if (spec.min !== undefined) p = Math.max(spec.min, p)
    if (spec.max !== undefined) p = Math.min(spec.max, p)
    onchange(p, false)
  }

  function onwheel(e: WheelEvent) {
    if (document.activeElement !== e.currentTarget) return
    e.preventDefault()
    commit(fromPt(pt, u) + (e.deltaY < 0 ? u.step : -u.step))
  }
</script>

<Field label={spec.label} help={spec.help} inline onreset={() => onchange(spec.default, false)}>
  <span class="len">
    <input
      class="input"
      type="number"
      step={u.step}
      value={fromPt(pt, u)}
      onchange={(e) => commit(parseFloat(e.currentTarget.value))}
      {onwheel}
    />
    <span class="unit">{u.label}</span>
  </span>
</Field>

<style>
  .len {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .input {
    width: 72px;
    text-align: right;
  }
  .input::-webkit-inner-spin-button {
    display: none;
  }
  .unit {
    width: 18px;
    color: var(--text-faint);
  }
</style>
