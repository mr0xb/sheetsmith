<script lang="ts">
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()
  let on = $derived(Boolean(value))
</script>

<Field label={spec.label} help={spec.help} inline>
  <button
    class="switch"
    class:on
    role="switch"
    aria-checked={on}
    aria-label={spec.label}
    onclick={() => onchange(!on, false)}
  ><span></span></button>
</Field>

<style>
  .switch {
    position: relative;
    width: 28px;
    height: 16px;
    padding: 0;
    border: none;
    border-radius: 8px;
    background: var(--slider-track);
    cursor: pointer;
    transition: background 0.12s;
  }
  .switch span {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: #fff;
    transition: transform 0.12s;
  }
  .switch.on {
    background: var(--accent);
  }
  .switch.on span {
    transform: translateX(12px);
  }
</style>
