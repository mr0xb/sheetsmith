<!-- Left tool strip (Photoshop-style). -->
<script lang="ts">
  import { formatShortcut, getCommand, runCommand } from '../lib/commands'
  import { app } from '../lib/state.svelte'
  import Icon, { type IconName } from './Icon.svelte'

  const tools: { cmd: string; icon: IconName; active?: () => boolean }[] = [
    { cmd: 'tool.select', icon: 'pointer', active: () => app.tool === 'select' },
    { cmd: 'tool.hand', icon: 'hand', active: () => app.tool === 'hand' },
  ]
  const actions: { cmd: string; icon: IconName }[] = [
    { cmd: 'view.zoomIn', icon: 'zoom-in' },
    { cmd: 'view.zoomOut', icon: 'zoom-out' },
    { cmd: 'view.fit', icon: 'fit' },
  ]
  const sticker: { cmd: string; icon: IconName }[] = [
    { cmd: 'file.import', icon: 'import' },
    { cmd: 'sticker.addText', icon: 'type' },
    { cmd: 'sticker.duplicate', icon: 'copy-plus' },
    { cmd: 'sticker.rotateLeft', icon: 'rotate-ccw' },
    { cmd: 'sticker.rotateRight', icon: 'rotate-cw' },
    { cmd: 'sticker.flipH', icon: 'flip-h' },
    { cmd: 'sticker.flipV', icon: 'flip-v' },
    { cmd: 'sticker.delete', icon: 'trash' },
  ]

  function tip(id: string) {
    const c = getCommand(id)
    return c ? `${c.label}${c.shortcut ? ` (${formatShortcut(c.shortcut)})` : ''}` : id
  }
</script>

<aside class="tools">
  {#each tools as t (t.cmd)}
    <button class="tool" class:active={t.active?.()} title={tip(t.cmd)} onclick={() => runCommand(t.cmd)}>
      <Icon name={t.icon} size={17} />
    </button>
  {/each}
  <div class="sep"></div>
  {#each actions as t (t.cmd)}
    <button class="tool" title={tip(t.cmd)} onclick={() => runCommand(t.cmd)}><Icon name={t.icon} size={17} /></button>
  {/each}
  <div class="sep"></div>
  {#each sticker as t (t.cmd)}
    <button class="tool" title={tip(t.cmd)} disabled={!(getCommand(t.cmd)?.enabled?.() ?? true)} onclick={() => runCommand(t.cmd)}>
      <Icon name={t.icon} size={17} />
    </button>
  {/each}
</aside>

<style>
  .tools {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 2px;
    width: 40px;
    padding: 6px 0;
    background: var(--bg-chrome);
    border-right: 1px solid var(--border);
  }
  .tool {
    width: 30px;
    height: 30px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    border-radius: 4px;
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
  }
  .tool:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }
  .tool.active {
    background: var(--bg-active);
    color: var(--text);
  }
  .tool:disabled {
    opacity: 0.35;
    cursor: default;
  }
  .sep {
    width: 22px;
    height: 1px;
    margin: 5px 0;
    background: var(--border);
  }
</style>
