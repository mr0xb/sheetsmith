<!-- Edit › Settings: a searchable tree of pages on the left (lib/settingsTree.ts),
     the selected page on the right. Changes apply immediately and are saved
     with the rest of the preferences, as are the last page and collapsed groups. -->
<script lang="ts">
  import { tick } from 'svelte'
  import { locate, searchTree, splitMatch, visibleRows, type Located, type SettingsNode } from '../lib/settingsTree'
  import { app } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  const DEFAULT_PAGE = 'appearance'

  let query = $state('')
  let searchEl: HTMLInputElement | undefined = $state()
  let treeEl: HTMLElement | undefined = $state()

  const keep = $derived(searchTree(query))
  const collapsed = $derived(new Set(app.prefs.settingsCollapsed))
  const rows = $derived(visibleRows(keep, collapsed))
  const current: Located = $derived(locate(app.prefs.settingsPage) ?? locate(DEFAULT_PAGE)!)
  const selectedId = $derived(current.node.id)

  // A search that hides the open page moves to the first page it found.
  $effect(() => {
    if (keep && !keep.has(selectedId)) {
      const first = rows.find((r) => r.node.component) ?? rows[0]
      if (first) select(first.node.id)
    }
  })

  $effect(() => {
    searchEl?.focus()
  })

  function select(id: string) {
    app.prefs.settingsPage = id
  }

  function setCollapsed(id: string, value: boolean) {
    const s = new Set(app.prefs.settingsCollapsed)
    if (value) s.add(id)
    else s.delete(id)
    app.prefs.settingsCollapsed = [...s]
  }

  const isOpen = (n: SettingsNode) => !!n.children && (!!keep || !collapsed.has(n.id))

  async function focusRow(id: string) {
    await tick()
    treeEl?.querySelector<HTMLElement>(`[data-id="${id}"]`)?.focus()
  }

  function go(id: string) {
    select(id)
    focusRow(id)
  }

  function onTreeKey(e: KeyboardEvent) {
    const i = rows.findIndex((r) => r.node.id === selectedId)
    const row = rows[i]
    if (!row) return
    const n = row.node
    switch (e.key) {
      case 'ArrowDown':
        if (i < rows.length - 1) go(rows[i + 1].node.id)
        break
      case 'ArrowUp':
        if (i > 0) go(rows[i - 1].node.id)
        else searchEl?.focus()
        break
      case 'Home':
        go(rows[0].node.id)
        break
      case 'End':
        go(rows[rows.length - 1].node.id)
        break
      case 'ArrowRight':
        if (n.children && !isOpen(n)) setCollapsed(n.id, false)
        else if (n.children) go(n.children[0].id)
        break
      case 'ArrowLeft':
        if (n.children && isOpen(n) && !keep) setCollapsed(n.id, true)
        else if (row.path.length) go(row.path[row.path.length - 1].id)
        break
      case 'Enter':
      case ' ':
        if (n.children && !keep) setCollapsed(n.id, isOpen(n))
        break
      default:
        // Typing in the tree searches, as in IntelliJ.
        if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
          query += e.key
          searchEl?.focus()
        } else return
    }
    e.preventDefault()
  }

  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'Enter') {
      e.preventDefault()
      focusRow(selectedId)
    } else if (e.key === 'Escape' && query) {
      e.stopPropagation() // clear the search instead of closing
      query = ''
    }
  }

  const close = () => (app.settingsOpen = false)
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

{#snippet label(text: string)}
  {@const [a, m, b] = splitMatch(text, query)}
  {a}{#if m}<mark>{m}</mark>{/if}{b}
{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="Settings">
    <header>
      <span>Settings</span>
      <button class="btn ghost icon" onclick={close} aria-label="Close"><Icon name="x" size={15} /></button>
    </header>
    <div class="body">
      <nav>
        <label class="search">
          <Icon name="search" size={13} />
          <input
            bind:this={searchEl}
            bind:value={query}
            onkeydown={onSearchKey}
            placeholder="Search settings"
            aria-label="Search settings"
            spellcheck="false"
          />
          {#if query}
            <button class="clear" onclick={() => (query = '')} aria-label="Clear search"><Icon name="x" size={12} /></button>
          {/if}
        </label>
        <!-- Focus is on the rows (roving tabindex), not the tree itself. -->
        <!-- svelte-ignore a11y_interactive_supports_focus -->
        <div class="tree" role="tree" aria-label="Settings pages" bind:this={treeEl} onkeydown={onTreeKey}>
          {#each rows as r (r.node.id)}
            {@const n = r.node}
            <div
              class="item"
              class:selected={n.id === selectedId}
              class:group={!!n.children}
              role="treeitem"
              aria-level={r.depth + 1}
              aria-selected={n.id === selectedId}
              aria-expanded={n.children ? isOpen(n) : undefined}
              tabindex={n.id === selectedId ? 0 : -1}
              data-id={n.id}
              style:padding-left="{6 + r.depth * 16}px"
              onclick={() => select(n.id)}
              ondblclick={() => n.children && !keep && setCollapsed(n.id, isOpen(n))}
            >
              {#if n.children}
                <button
                  class="twisty"
                  tabindex="-1"
                  aria-hidden="true"
                  onclick={(e) => {
                    e.stopPropagation()
                    if (!keep) setCollapsed(n.id, isOpen(n))
                  }}><Icon name={isOpen(n) ? 'chevron-down' : 'chevron-right'} size={13} /></button
                >
              {:else}
                <span class="twisty"></span>
              {/if}
              <span class="name">{@render label(n.label)}</span>
            </div>
          {:else}
            <p class="empty muted">Nothing found</p>
          {/each}
        </div>
      </nav>

      <main>
        <div class="crumbs">
          {#each current.path as p (p.id)}
            <button class="crumb" onclick={() => select(p.id)}>{p.label}</button>
            <Icon name="chevron-right" size={12} />
          {/each}
          <span class="crumb here">{current.node.label}</span>
        </div>
        <div class="page">
          {#if current.node.component}
            {@const Page = current.node.component}
            {#key current.node.id}<Page />{/key}
          {:else if current.node.children}
            <div class="links">
              {#each current.node.children as c (c.id)}
                <button class="link" onclick={() => select(c.id)}>
                  <span class="link-title">{c.label}<Icon name="chevron-right" size={13} /></span>
                  {#if c.description}<span class="muted">{c.description}</span>{/if}
                </button>
              {/each}
            </div>
          {/if}
        </div>
      </main>
    </div>
    <footer>
      <span class="spacer"></span>
      <button class="btn primary" onclick={close}>Done</button>
    </footer>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 1500;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.45);
  }
  .dialog {
    width: min(860px, 94vw);
    height: min(620px, 88vh);
    display: flex;
    flex-direction: column;
    background: var(--bg-panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    box-shadow: var(--menu-shadow);
    overflow: hidden;
  }
  header,
  footer {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px 8px 14px;
  }
  header {
    justify-content: space-between;
    font-weight: 600;
    border-bottom: 1px solid var(--border);
  }
  footer {
    border-top: 1px solid var(--border);
  }
  .spacer {
    flex: 1;
  }
  .body {
    flex: 1;
    display: flex;
    min-height: 0;
  }

  /* ---- Tree ---- */
  nav {
    width: 220px;
    flex: none;
    display: flex;
    flex-direction: column;
    background: var(--bg-chrome);
    border-right: 1px solid var(--border);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 8px;
    padding: 0 6px;
    height: 26px;
    background: var(--bg-input);
    border: 1px solid var(--border);
    border-radius: 4px;
    color: var(--text-faint);
  }
  .search:focus-within {
    border-color: var(--accent);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: none;
    background: transparent;
  }
  .clear {
    display: flex;
    padding: 2px;
    border: 0;
    border-radius: 3px;
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
  }
  .clear:hover {
    background: var(--bg-hover);
  }
  .tree {
    flex: 1;
    overflow-y: auto;
    padding: 0 0 8px;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 24px;
    padding-right: 8px;
    cursor: pointer;
    white-space: nowrap;
    outline: none;
  }
  .item:hover {
    background: var(--bg-hover);
  }
  .item.selected {
    background: var(--accent-soft);
  }
  .tree:focus-within .item.selected {
    background: var(--accent);
    color: var(--accent-text);
  }
  .item.group .name {
    font-weight: 600;
  }
  .twisty {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    flex: none;
    padding: 0;
    border: 0;
    background: transparent;
    color: inherit;
    opacity: 0.75;
    cursor: pointer;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  mark {
    background: color-mix(in srgb, var(--warning) 45%, transparent);
    color: inherit;
    border-radius: 2px;
  }
  .empty {
    margin: 8px 14px;
    font-size: 11px;
  }

  /* ---- Page ---- */
  main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 10px 18px 8px;
    color: var(--text-faint);
    border-bottom: 1px solid var(--border);
  }
  .crumb {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text-dim);
    cursor: pointer;
  }
  .crumb:hover {
    color: var(--text);
    text-decoration: underline;
  }
  .crumb.here {
    color: var(--text);
    font-weight: 600;
    cursor: default;
  }
  .page {
    flex: 1;
    overflow-y: auto;
    padding: 14px 18px 16px;
  }
  .links {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .link {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-input);
    text-align: left;
    cursor: pointer;
  }
  .link:hover {
    border-color: var(--border-strong);
  }
  .link-title {
    display: flex;
    align-items: center;
    gap: 4px;
    font-weight: 600;
    color: var(--accent);
  }
  .link .muted {
    font-size: 11px;
  }
</style>
