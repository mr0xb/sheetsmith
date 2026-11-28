<script lang="ts">
  import Field from './Field.svelte'
  import type { ControlProps } from './registry'

  let { spec, value, onchange }: ControlProps = $props()
  let hex = $derived(String(value ?? spec.default))

  function commitText(v: string) {
    v = v.trim()
    if (!v.startsWith('#')) v = '#' + v
    if (/^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(v)) onchange(v.toLowerCase(), false)
  }
</script>

<Field label={spec.label} help={spec.help} inline onreset={() => onchange(spec.default, false)}>
  <span class="color">
    <label class="swatch" style="background:{hex}">
      <input type="color" value={hex} oninput={(e) => onchange(e.currentTarget.value, true)} />
    </label>
    <input class="input" value={hex} maxlength="7" onchange={(e) => commitText(e.currentTarget.value)} />
  </span>
</Field>

<style>
  .color {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .swatch {
    position: relative;
    width: 22px;
    height: 22px;
    border-radius: 4px;
    border: 1px solid var(--border-strong);
    cursor: pointer;
    overflow: hidden;
  }
  .swatch input {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  .input {
    width: 72px;
    font-family: ui-monospace, monospace;
    text-transform: lowercase;
  }
</style>
