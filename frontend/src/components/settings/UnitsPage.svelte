<!-- Settings › Editor › Units: the measurement unit shown in the panels. -->
<script lang="ts">
  import { app } from '../../lib/state.svelte'
  import { UNITS } from '../../lib/units'

  const unitNames: Record<string, string> = { in: 'Inches', mm: 'Millimeters', cm: 'Centimeters', pt: 'Points' }
</script>

<h3>Measurement units</h3>
<div class="segmented" role="radiogroup" aria-label="Measurement units">
  {#each UNITS as u (u.id)}
    <button
      class:active={app.prefs.unit === u.id}
      role="radio"
      aria-checked={app.prefs.unit === u.id}
      onclick={() => (app.prefs.unit = u.id)}>{unitNames[u.id] ?? u.label}</button
    >
  {/each}
</div>
<p class="muted hint">Used for page sizes, layout measurements and sticker sizes. Files always store exact sizes.</p>

<style>
  h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 600;
  }
  .segmented {
    display: inline-flex;
    border: 1px solid var(--border);
    border-radius: 5px;
    overflow: hidden;
  }
  .segmented button {
    padding: 5px 12px;
    border: 0;
    background: var(--bg-input);
    cursor: pointer;
  }
  .segmented button + button {
    border-left: 1px solid var(--border);
  }
  .segmented button.active {
    background: var(--accent);
    color: var(--accent-text);
  }
  .hint {
    font-size: 11px;
    line-height: 1.5;
  }
</style>
