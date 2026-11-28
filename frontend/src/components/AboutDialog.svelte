<!-- Help › About: logo, version, build and links. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { BrowserOpenURL } from '../../wailsjs/runtime/runtime'
  import logo from '../assets/logo.svg'
  import { api } from '../lib/api'
  import { app } from '../lib/state.svelte'
  import type { AboutInfo } from '../lib/types'
  import { updates } from '../lib/updates.svelte'
  import Icon from './Icon.svelte'

  let info = $state<AboutInfo | null>(null)
  let showCredits = $state(false)
  let copied = $state(false)

  // Open-source components bundled in the app.
  const credits: [string, string][] = [
    ['Wails', 'MIT'],
    ['Svelte', 'MIT'],
    ['Lucide icons', 'ISC'],
    ['PDFium (via go-pdfium)', 'BSD-3-Clause / MIT'],
    ['wazero', 'Apache-2.0'],
    ['oksvg (Fyne fork) & rasterx', 'BSD-3-Clause'],
    ['golang.org/x/image', 'BSD-3-Clause'],
    ['libavif & dav1d (via gen2brain/avif)', 'BSD-2-Clause / MIT'],
    ['gen2brain/heic', 'MIT'],
    ['purego', 'Apache-2.0'],
  ]

  onMount(async () => {
    try {
      info = await api.about()
    } catch (e) {
      app.error(e)
    }
  })

  let built = $derived.by(() => {
    if (!info?.date) return ''
    const d = new Date(info.date)
    return isNaN(+d) ? info.date : d.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
  })

  function details(): string {
    if (!info) return ''
    return [
      `${info.name} ${info.version} (build ${info.build})`,
      info.commit && `Commit: ${info.commit}${info.modified ? ' (modified)' : ''}`,
      built && `Built: ${built}`,
      `Platform: ${info.platform}`,
      `Go ${info.go}${info.wails ? ` · Wails ${info.wails}` : ''}`,
    ]
      .filter(Boolean)
      .join('\n')
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(details())
      copied = true
      setTimeout(() => (copied = false), 1500)
    } catch (e) {
      app.error(e)
    }
  }

  const close = () => (app.aboutOpen = false)

  /** Shows the full result (with release notes) in the update dialog. */
  function updateDetails() {
    close()
    updates.open = true
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="About Sheetsmith">
    <button class="btn ghost icon close" onclick={close} aria-label="Close"><Icon name="x" size={15} /></button>
    <img class="logo" src={logo} alt="" draggable="false" />
    <h1>Sheetsmith</h1>
    <p class="tagline">Sticker & print sheet designer</p>

    {#if info}
      <p class="version">Version {info.version} <span class="muted">(build {info.build})</span></p>
      <dl>
        {#if info.commit}<dt>Commit</dt><dd class="mono">{info.commit}{info.modified ? ' (modified)' : ''}</dd>{/if}
        {#if built}<dt>Built</dt><dd>{built}</dd>{/if}
        <dt>Platform</dt><dd>{info.platform}</dd>
        <dt>Runtime</dt><dd>Go {info.go}{#if info.wails}&nbsp;· Wails {info.wails}{/if}</dd>
      </dl>
    {/if}

    <div class="update" aria-live="polite">
      {#if updates.checking}
        <span class="spin"><Icon name="loader" size={13} /></span>Checking for updates…
      {:else if updates.error}
        <span class="danger"><Icon name="circle-x" size={13} /></span>Couldn't check for updates.
        <button class="link" title={updates.error} onclick={updateDetails}>Details…</button>
      {:else if updates.result?.available}
        <span class="accent"><Icon name="download" size={13} /></span>Version {updates.result.latest} is available.
        <button class="link" onclick={updateDetails}>What's new…</button>
      {:else if updates.result}
        <span class="success"><Icon name="circle-check" size={13} /></span>
        {updates.result.ahead ? `Newer than the latest release (${updates.result.latest}).` : 'Sheetsmith is up to date.'}
      {:else}
        <button class="btn small" onclick={() => updates.check()}>Check for Updates</button>
      {/if}
    </div>

    <div class="actions">
      <button class="btn primary" onclick={() => BrowserOpenURL(info?.repoUrl ?? 'https://github.com/mr0xb/sheetsmith')}>
        <Icon name="external" size={14} />github.com/mr0xb/sheetsmith
      </button>
      <button class="btn" onclick={copy} title="Copy version details (useful for bug reports)">
        <Icon name={copied ? 'check' : 'copy'} size={14} />{copied ? 'Copied' : 'Copy details'}
      </button>
    </div>

    <button class="credits-toggle" onclick={() => (showCredits = !showCredits)}>
      <Icon name={showCredits ? 'chevron-down' : 'chevron-right'} size={12} />Open-source components
    </button>
    {#if showCredits}
      <ul class="credits">
        {#each credits as [name, license] (name)}
          <li><span>{name}</span><span class="muted">{license}</span></li>
        {/each}
      </ul>
    {/if}

    <p class="copyright muted">{info?.copyright ?? ''}</p>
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
    position: relative;
    width: 400px;
    max-height: 90vh;
    overflow-y: auto;
    padding: 28px 28px 16px;
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    background: var(--bg-panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--menu-shadow);
  }
  .close {
    position: absolute;
    top: 8px;
    right: 8px;
  }
  .logo {
    width: 96px;
    height: 96px;
  }
  h1 {
    margin: 10px 0 2px;
    font-size: 20px;
    font-weight: 600;
  }
  .tagline {
    margin: 0;
    color: var(--text-dim);
  }
  .version {
    margin: 14px 0 8px;
    font-size: 13px;
  }
  dl {
    display: grid;
    grid-template-columns: auto auto;
    gap: 3px 12px;
    margin: 0;
    font-size: 11px;
    user-select: text;
  }
  dt {
    text-align: right;
    color: var(--text-faint);
  }
  dd {
    margin: 0;
    text-align: left;
    color: var(--text-dim);
  }
  .mono {
    font-family: ui-monospace, monospace;
  }
  .update {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 4px 6px;
    min-height: 24px;
    margin: 12px 0 0;
    font-size: 11px;
    color: var(--text-dim);
  }
  .update > span {
    display: flex;
  }
  .accent {
    color: var(--accent);
  }
  .success {
    color: var(--success);
  }
  .danger {
    color: var(--danger);
  }
  .spin {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .link {
    padding: 0;
    border: none;
    background: none;
    color: var(--accent);
    font-size: inherit;
    cursor: pointer;
  }
  .link:hover {
    color: var(--accent-hover);
    text-decoration: underline;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    margin: 18px 0 10px;
  }
  .credits-toggle {
    display: flex;
    align-items: center;
    gap: 4px;
    border: none;
    background: none;
    color: var(--text-dim);
    font-size: 11px;
    cursor: pointer;
  }
  .credits-toggle:hover {
    color: var(--text);
  }
  .credits {
    width: 100%;
    margin: 6px 0 0;
    padding: 8px 10px;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-input);
    font-size: 11px;
    text-align: left;
  }
  .credits li {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    padding: 2px 0;
  }
  .copyright {
    margin: 12px 0 0;
    font-size: 11px;
  }
</style>
