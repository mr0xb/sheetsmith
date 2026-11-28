<script lang="ts">
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()

  let num = $derived(Number(value ?? spec.default) || 0)
  let min = $derived(spec.min ?? 0)
  let max = $derived(spec.max ?? 100)
  let step = $derived(spec.step || 1)
  let decimals = $derived(step >= 1 ? 0 : Math.min(3, Math.ceil(-Math.log10(step))))
  let pct = $derived(((num - min) / (max - min)) * 100)
  let def = $derived(Number(spec.default) || 0)
  // Bipolar sliders (e.g. -100..100 with default 0) fill from the center.
  let origin = $derived(min < 0 && max > 0 ? ((def - min) / (max - min)) * 100 : 0)

  function commit(v: number, continuous: boolean) {
    if (Number.isNaN(v)) return
    onchange(Math.min(max, Math.max(min, +v.toFixed(decimals))), continuous)
  }
</script>

<Field label={spec.label} help={spec.help} onreset={() => onchange(spec.default, false)}>
  {#snippet trailing()}
    <span class="num">
      <input
        class="input"
        type="number"
        {min}
        {max}
        {step}
        value={num.toFixed(decimals)}
        onchange={(e) => commit(parseFloat(e.currentTarget.value), false)}
      />{#if spec.unit}<span class="unit">{spec.unit}</span>{/if}
    </span>
  {/snippet}
  <input
    class="slider"
    type="range"
    {min}
    {max}
    {step}
    value={num}
    style="--lo:{Math.min(origin, pct)}%; --hi:{Math.max(origin, pct)}%"
    oninput={(e) => commit(parseFloat(e.currentTarget.value), true)}
    ondblclick={() => onchange(spec.default, false)}
  />
</Field>

<style>
  .num {
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }
  .num .input {
    width: 54px;
    height: 20px;
    text-align: right;
    padding: 0 4px;
  }
  .num .input::-webkit-inner-spin-button {
    display: none;
  }
  .unit {
    color: var(--text-faint);
    font-size: 11px;
    min-width: 12px;
  }
  .slider {
    -webkit-appearance: none;
    appearance: none;
    width: 100%;
    height: 14px;
    margin: 0;
    background: transparent;
    cursor: pointer;
  }
  .slider::-webkit-slider-runnable-track {
    height: 3px;
    border-radius: 2px;
    background: linear-gradient(
      to right,
      var(--slider-track) var(--lo),
      var(--accent) var(--lo),
      var(--accent) var(--hi),
      var(--slider-track) var(--hi)
    );
  }
  .slider::-webkit-slider-thumb {
    -webkit-appearance: none;
    width: 12px;
    height: 12px;
    margin-top: -4.5px;
    border-radius: 50%;
    background: var(--text);
    border: 2px solid var(--bg-panel);
    box-shadow: 0 0 0 1px var(--border-strong);
  }
  .slider:hover::-webkit-slider-thumb {
    background: var(--accent-text);
    box-shadow: 0 0 0 1px var(--accent);
  }
</style>
