<!-- Settings › Tools › MCP Server: turns the MCP server (app_mcp.go) on or off, sets
     its listen address and port, and shows how to connect an AI client to it. -->
<script lang="ts">
  import { api, type MCPStatus } from '../../lib/api'
  import { app } from '../../lib/state.svelte'
  import Icon from '../Icon.svelte'

  let status = $state<MCPStatus | null>(null)
  let port = $state(7345)
  let host = $state('127.0.0.1')
  let showToken = $state(false)
  let busy = $state(false)
  /** URL the connect snippets use: this computer's or one for other machines. */
  let target = $state('')

  async function run(fn: () => Promise<MCPStatus>) {
    busy = true
    try {
      status = await fn()
      port = status.port
      host = status.host
    } catch (e) {
      app.error(e)
      status = await api.mcpStatus().catch(() => status)
    } finally {
      busy = false
    }
  }

  $effect(() => {
    run(api.mcpStatus)
  })

  const toggle = () => status && run(() => api.setMCP(!status!.enabled, host, port))
  const apply = () =>
    status && (port !== status.port || host.trim() !== status.host) && run(() => api.setMCP(status!.enabled, host, port))

  const urls = $derived(status ? [status.url, ...status.networkUrls.filter((u) => u !== status!.url)] : [])
  const url = $derived(urls.includes(target) ? target : (urls[0] ?? ''))

  function newToken() {
    run(api.regenerateMCPToken).then(() => app.toast('New token made: update your MCP clients', 'info'))
  }

  const claudeCmd = $derived(
    status ? `claude mcp add --transport http sheetsmith ${url} --header "Authorization: Bearer ${status.token}"` : '',
  )
  const jsonConfig = $derived(
    status
      ? JSON.stringify(
          { mcpServers: { sheetsmith: { type: 'http', url, headers: { Authorization: `Bearer ${status.token}` } } } },
          null,
          2,
        )
      : '',
  )

  async function copy(text: string, what: string) {
    try {
      await navigator.clipboard.writeText(text)
      app.toast(`${what} copied`, 'success')
    } catch (e) {
      app.error(e)
    }
  }
</script>

{#if status}
  <h3>MCP server</h3>
  <div class="row">
    <span class="grow">
      <span class="title">Let AI assistants use Sheetsmith</span>
      <span class="muted hint">
        MCP clients (Claude Code, Claude Desktop, …) can read and edit the open sheet, open and save projects, and
        export. Changes show here and can be undone.
      </span>
    </span>
    <button
      class="switch"
      class:on={status.enabled}
      role="switch"
      aria-checked={status.enabled}
      aria-label="MCP server"
      disabled={busy}
      onclick={toggle}><span></span></button
    >
  </div>

  {#if status.enabled}
    <div class="row">
      <label class="field" title="127.0.0.1: this computer only. 0.0.0.0: every network this computer is on. Or one of this computer's addresses.">
        <span class="muted">Listen on</span>
        <input
          class="input mono host"
          list="mcp-addresses"
          spellcheck="false"
          autocomplete="off"
          placeholder="127.0.0.1"
          bind:value={host}
          onchange={apply}
          onkeydown={(e) => e.key === 'Enter' && apply()}
        />
        <datalist id="mcp-addresses">
          {#each status.addresses as a (a)}
            <option value={a}
              >{a === '127.0.0.1' ? 'This computer only' : a === '0.0.0.0' || a === '::' ? 'All networks' : 'This address only'}</option
            >
          {/each}
        </datalist>
      </label>
      <label class="field">
        <span class="muted">Port</span>
        <input
          class="input port"
          type="number"
          min="1024"
          max="65535"
          bind:value={port}
          onchange={apply}
          onkeydown={(e) => e.key === 'Enter' && apply()}
        />
      </label>
      <span class="grow state" class:bad={!!status.error}>
        {#if status.error}
          <Icon name="alert" size={13} />{status.error}
        {:else if status.running}
          <span class="dot"></span>{#if status.network && (status.host === '0.0.0.0' || status.host === '::')}Running on
            all networks, port {status.port}{:else}Running at <code>{status.network ? status.networkUrls[0] : status.url}</code
            >{/if} · {status.tools} tools
        {:else}
          Starting…
        {/if}
      </span>
    </div>

    <div class="row">
      <label class="field grow">
        <span class="muted">Token</span>
        <input class="input mono grow" readonly type={showToken ? 'text' : 'password'} value={status.token} />
      </label>
      <button class="btn icon" onclick={() => (showToken = !showToken)} aria-label={showToken ? 'Hide token' : 'Show token'}
        ><Icon name={showToken ? 'eye-off' : 'eye'} size={14} /></button
      >
      <button class="btn" onclick={() => copy(status!.token, 'Token')}><Icon name="copy" size={14} />Copy</button>
      <button class="btn" onclick={newToken} disabled={busy}><Icon name="rotate-ccw" size={14} />New Token</button>
    </div>

    {#if status.network}
      <p class="warn">
        <Icon name="alert" size={13} />
        <span>
          Other machines on your network can connect with the token, and use Sheetsmith to read and write files as you.
          The connection isn't encrypted, so anyone on the network can see the token: only do this on networks you
          trust, and make a new token when you're done. Your firewall may also need to allow port {status.port}.
        </span>
      </p>
      {#if status.running && status.networkUrls.length === 0}
        <p class="muted hint">This computer has no network address right now.</p>
      {/if}
    {/if}

    <div class="connect">
      {#if urls.length > 1}
        <label class="connect-head field">
          <span class="muted">Connect from</span>
          <select class="input mono grow" value={url} onchange={(e) => (target = e.currentTarget.value)}>
            {#each urls as u, i (u)}
              <option value={u}>{i === 0 ? `This computer (${u})` : `Another machine (${u})`}</option>
            {/each}
          </select>
        </label>
      {/if}
      <div class="connect-head">
        <span class="muted">Claude Code</span>
        <button class="btn small" onclick={() => copy(claudeCmd, 'Command')}><Icon name="copy" size={12} />Copy</button>
      </div>
      <pre class="mono">{claudeCmd.replace(status.token, showToken ? status.token : '••••••••')}</pre>
      <div class="connect-head">
        <span class="muted">Other clients (JSON config)</span>
        <button class="btn small" onclick={() => copy(jsonConfig, 'Config')}><Icon name="copy" size={12} />Copy</button>
      </div>
      <pre class="mono">{jsonConfig.replace(status.token, showToken ? status.token : '••••••••')}</pre>
    </div>
    <p class="muted hint">
      {status.network
        ? 'Programs on this computer and on other machines can connect, but only with the token.'
        : 'Only programs on this computer can connect, and only with the token.'}
      A connected client can import any image you can read and save or export wherever you can write, so only connect clients
      you trust.
    </p>
  {/if}
{/if}

<style>
  h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 600;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-bottom: 8px;
  }
  .grow {
    flex: 1;
    min-width: 0;
  }
  .title {
    display: block;
    margin-bottom: 2px;
  }
  .hint {
    display: block;
    font-size: 11px;
  }
  p.hint {
    margin: 4px 0 10px;
  }
  .field {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .port {
    width: 80px;
  }
  .host {
    width: 130px;
  }
  .warn {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    margin: 0 0 8px;
    padding: 6px 8px;
    border: 1px solid var(--danger);
    border-radius: 5px;
    font-size: 11px;
    color: var(--text);
  }
  .warn :global(svg) {
    flex: none;
    margin-top: 1px;
    color: var(--danger);
  }
  .connect-head.field {
    margin-bottom: 4px;
  }
  select.input {
    min-width: 0;
  }
  .mono,
  code {
    font-family: ui-monospace, 'SF Mono', 'Cascadia Code', 'DejaVu Sans Mono', monospace;
    font-size: 11px;
  }
  .state {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text-dim);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .state.bad {
    color: var(--danger);
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--success);
    flex: none;
  }
  .connect {
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg-input);
    padding: 6px 8px;
  }
  .connect-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  pre {
    margin: 4px 0 8px;
    white-space: pre-wrap;
    word-break: break-all;
    user-select: text;
    -webkit-user-select: text;
    color: var(--text);
  }
  pre:last-child {
    margin-bottom: 2px;
  }
  .switch {
    position: relative;
    flex: none;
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
