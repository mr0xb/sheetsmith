<!-- A dropdown/context menu listing commands by ID ('-' = separator).
     Commands with a `submenu` open a nested menu on hover, click or →.
     Keyboard: ↑/↓/Home/End move, → or Enter opens a submenu, ← or Escape
     closes it, Enter/Space runs the focused item, Escape closes the menu. -->
<script lang="ts" module>
  // Where the pointer is, and where it was resting when the open menu
  // appeared (see hover).
  let pointer = ''
  let restingAt = ''
  window.addEventListener('pointermove', (e) => (pointer = `${e.clientX},${e.clientY}`), true)
</script>

<script lang="ts">
  import { onMount } from 'svelte'
  import { formatShortcut, getCommand, runCommand } from '../lib/commands'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'

  let {
    items,
    x,
    y,
    onclose,
    nested = false,
    flipX,
    openSubmenu = '',
    focusFirst = false,
    onback,
  }: {
    items: string[]
    x: number
    y: number
    onclose: () => void
    /** A submenu: its parent menu handles outside clicks and window keys. */
    nested?: boolean
    /** Where to put the menu's right edge if it doesn't fit at x (a submenu's parent's left edge). */
    flipX?: number
    /** ID of a submenu item to open (with keyboard focus) right away. */
    openSubmenu?: string
    /** Focus the first item on open (opened from the keyboard). */
    focusFirst?: boolean
    /** Closes this submenu and returns focus to its parent item. */
    onback?: () => void
  } = $props()

  let el: HTMLDivElement
  let pos = $state<{ x: number; y: number } | null>(null)
  let sub = $state<{ id: string; x: number; y: number; flipX: number; focus: boolean } | null>(null)
  let hoverTimer: ReturnType<typeof setTimeout> | undefined

  onMount(() => {
    // Keep the menu on screen.
    const r = el.getBoundingClientRect()
    let px = x
    if (px + r.width > window.innerWidth - 4) px = flipX !== undefined && flipX - r.width >= 4 ? flipX - r.width : window.innerWidth - r.width - 4
    pos = { x: Math.max(4, px), y: Math.max(4, Math.min(y, window.innerHeight - r.height - 4)) }
    if (!nested) restingAt = pointer

    if (openSubmenu) {
      const b = el.querySelector<HTMLButtonElement>(`:scope > .item[data-id="${openSubmenu}"]`)
      if (b) {
        b.focus()
        showSub(openSubmenu, b, true)
      }
    } else if (focusFirst) {
      move(0, 'first')
    } else {
      el.focus({ preventScroll: true }) // so arrow keys work right away
    }
    if (nested) return () => clearTimeout(hoverTimer)

    const close = (e: Event) => {
      if (!el.contains(e.target as Node)) onclose()
    }
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onclose()
    setTimeout(() => window.addEventListener('pointerdown', close, true))
    window.addEventListener('keydown', key)
    window.addEventListener('blur', onclose)
    return () => {
      clearTimeout(hoverTimer)
      window.removeEventListener('pointerdown', close, true)
      window.removeEventListener('keydown', key)
      window.removeEventListener('blur', onclose)
    }
  })

  function pick(id: string) {
    onclose()
    runCommand(id)
  }

  function buttons(): HTMLButtonElement[] {
    return [...el.querySelectorAll<HTMLButtonElement>(':scope > .item:not(:disabled)')]
  }

  /** Moves focus among this menu's enabled items. */
  function move(step: number, to?: 'first' | 'last') {
    const bs = buttons()
    if (!bs.length) return
    const i = bs.indexOf(document.activeElement as HTMLButtonElement)
    const next = to === 'first' ? 0 : to === 'last' ? bs.length - 1 : i < 0 ? (step > 0 ? 0 : bs.length - 1) : (i + step + bs.length) % bs.length
    bs[next].focus()
  }

  function showSub(id: string, btn: HTMLElement, focus: boolean) {
    clearTimeout(hoverTimer)
    if (sub?.id === id && !focus) return
    getCommand(id)?.onSubmenuOpen?.()
    const r = btn.getBoundingClientRect()
    const box = el.getBoundingClientRect()
    sub = { id, x: box.right - 2, y: r.top - 5, flipX: box.left + 2, focus }
  }

  function closeSub(refocus: boolean) {
    const id = sub?.id
    sub = null
    if (refocus && id) el.querySelector<HTMLButtonElement>(`:scope > .item[data-id="${id}"]`)?.focus()
  }

  /**
   * Pointer moved over an item. Only real movement counts: a menu opened
   * from the keyboard under a resting mouse must keep its keyboard focus
   * (browsers send pointer events when content appears under the pointer).
   */
  function hover(e: PointerEvent, id: string) {
    const at = `${e.clientX},${e.clientY}`
    const btn = e.currentTarget as HTMLButtonElement
    if (at === restingAt) return
    restingAt = ''
    clearTimeout(hoverTimer)
    if (!btn.disabled) btn.focus({ preventScroll: true }) // one highlight for mouse and keyboard
    const c = getCommand(id)
    if (c?.submenu) hoverTimer = setTimeout(() => showSub(id, btn, false), 120)
    else if (sub) hoverTimer = setTimeout(() => closeSub(false), 200)
  }

  function onkeydown(e: KeyboardEvent) {
    const active = document.activeElement as HTMLElement | null
    const activeId = active?.parentElement === el ? active.dataset.id : undefined
    switch (e.key) {
      case 'ArrowDown':
        move(1)
        break
      case 'ArrowUp':
        move(-1)
        break
      case 'Home':
        move(0, 'first')
        break
      case 'End':
        move(0, 'last')
        break
      case 'ArrowRight':
        if (!activeId || !getCommand(activeId)?.submenu) return
        showSub(activeId, active!, true)
        break
      case 'ArrowLeft':
        if (!nested) return
        onback?.()
        break
      case 'Escape':
        if (!nested) return // the window handler closes the whole menu
        onback?.()
        break
      default:
        return
    }
    e.preventDefault()
    e.stopPropagation() // a submenu sits inside its parent's element
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class="menu"
  bind:this={el}
  style="left:{pos?.x ?? x}px; top:{pos?.y ?? y}px"
  role="menu"
  tabindex="-1"
  {onkeydown}
>
  {#each items as id, i (id + i)}
    {#if id === '-'}
      <div class="sep"></div>
    {:else}
      {@const c = getCommand(id)}
      {#if c}
        {@const enabled = c.enabled?.() ?? true}
        {#if c.submenu}
          <button
            class="item"
            class:open={sub?.id === id}
            role="menuitem"
            aria-haspopup="menu"
            aria-expanded={sub?.id === id}
            data-id={id}
            disabled={!enabled}
            onpointermove={(e) => hover(e, id)}
            onclick={(e) => (sub?.id === id && e.detail > 0 ? closeSub(false) : showSub(id, e.currentTarget, e.detail === 0))}
          >
            <span class="check"></span>
            <span class="label">{c.label}</span>
            <span class="kbd">{formatShortcut(c.shortcut)}</span>
            <span class="chevron"><Icon name="chevron-right" size={13} /></span>
          </button>
        {:else}
          <button
            class="item"
            role="menuitem"
            data-id={id}
            title={c.tooltip?.() || undefined}
            disabled={!enabled}
            onpointermove={(e) => hover(e, id)}
            onclick={() => pick(id)}
          >
            <span class="check">{#if c.checked?.()}<Icon name="check" size={13} />{/if}</span>
            <span class="label">{c.label}</span>
            {#if c.detail}
              <span class="kbd detail">{c.detail()}</span>
            {:else}
              <span class="kbd">{formatShortcut(c.shortcut)}</span>
            {/if}
          </button>
        {/if}
      {/if}
    {/if}
  {/each}
  {#if sub}
    {@const sc = getCommand(sub.id)}
    {#if sc?.submenu}
      {#key sub.id}
        <Menu
          items={sc.submenu()}
          x={sub.x}
          y={sub.y}
          flipX={sub.flipX}
          nested
          focusFirst={sub.focus}
          {onclose}
          onback={() => closeSub(true)}
        />
      {/key}
    {/if}
  {/if}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 1000;
    min-width: 220px;
    max-width: 480px;
    padding: 4px;
    background: var(--bg-menu);
    border: 1px solid var(--border);
    border-radius: 6px;
    box-shadow: var(--menu-shadow);
    outline: none;
  }
  .item {
    display: flex;
    align-items: center;
    width: 100%;
    height: 26px;
    padding: 0 8px 0 4px;
    border: none;
    border-radius: 4px;
    background: transparent;
    text-align: left;
    cursor: pointer;
    outline: none;
  }
  .item:hover:not(:disabled),
  .item:focus-visible:not(:disabled),
  .item:focus:not(:disabled),
  .item.open {
    background: var(--accent);
    color: var(--accent-text);
  }
  .item:hover:not(:disabled) .kbd,
  .item:focus:not(:disabled) .kbd,
  .item.open .kbd {
    color: inherit;
  }
  .item:disabled {
    color: var(--text-faint);
    cursor: default;
  }
  .check {
    width: 20px;
    flex: none;
    display: inline-flex;
    justify-content: center;
  }
  .label {
    flex: 1;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .kbd {
    margin-left: 24px;
    color: var(--text-faint);
    font-size: 11px;
    white-space: nowrap;
  }
  .kbd.detail {
    max-width: 220px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .chevron {
    display: inline-flex;
    margin-left: 6px;
    margin-right: -4px;
  }
  .sep {
    height: 1px;
    margin: 4px 6px;
    background: var(--border);
  }
</style>
