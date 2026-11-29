<!-- Settings › Appearance & Behavior › Panels: the dock's layout. -->
<script lang="ts">
  import { app, defaultLayoutPrefs } from '../../lib/state.svelte'
  import Icon from '../Icon.svelte'

  function resetLayout() {
    Object.assign(app.prefs, structuredClone(defaultLayoutPrefs))
    app.toast('Panel layout reset', 'info')
  }
</script>

<h3>Panel layout</h3>
<div class="row">
  <span class="muted hint">Restore the side panel's width, the Stickers list height and collapsed sections.</span>
  <button class="btn" onclick={resetLayout}><Icon name="rotate-ccw" size={14} />Reset Panel Layout</button>
</div>

<style>
  h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 600;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .hint {
    flex: 1;
    font-size: 11px;
    line-height: 1.5;
  }
</style>
