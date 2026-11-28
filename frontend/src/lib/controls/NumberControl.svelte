<script lang="ts">
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()
  let num = $derived(Number(value ?? spec.default) || 0)

  function commit(v: number) {
    if (Number.isNaN(v)) return
    if (spec.min !== undefined) v = Math.max(spec.min, v)
    if (spec.max !== undefined) v = Math.min(spec.max, v)
    if ((spec.step ?? 1) >= 1) v = Math.round(v)
    onchange(v, false)
  }
</script>

<Field label={spec.label} help={spec.help} inline onreset={() => onchange(spec.default, false)}>
  <div class="stepper">
    <button class="btn ghost icon small" onclick={() => commit(num - (spec.step || 1))} aria-label="Decrease">−</button>
    <input
      class="input"
      type="number"
      min={spec.min}
      max={spec.max}
      step={spec.step || 1}
      value={num}
      onchange={(e) => commit(parseFloat(e.currentTarget.value))}
    />
    <button class="btn ghost icon small" onclick={() => commit(num + (spec.step || 1))} aria-label="Increase">+</button>
  </div>
</Field>

<style>
  .stepper {
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .input {
    width: 52px;
    text-align: center;
  }
  .input::-webkit-inner-spin-button {
    display: none;
  }
</style>
