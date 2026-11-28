<!-- A question with a few choices (see lib/confirm.svelte.ts). Escape or a
     click outside cancels. -->
<script lang="ts">
  import { question, reply } from '../lib/confirm.svelte'
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && reply('cancel')} />

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="backdrop" onclick={(e) => e.target === e.currentTarget && reply('cancel')}>
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="confirm-title" aria-describedby="confirm-message">
    <header id="confirm-title">{question.title}</header>
    <p id="confirm-message">{question.message}</p>
    <footer>
      {#each question.choices as c (c.id)}
        <!-- svelte-ignore a11y_autofocus -->
        <button class="btn" class:primary={c.primary} autofocus={c.primary} onclick={() => reply(c.id)}>{c.label}</button>
      {/each}
    </footer>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 1700;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.45);
  }
  .dialog {
    width: 420px;
    background: var(--bg-panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    box-shadow: var(--menu-shadow);
  }
  header {
    padding: 12px 14px 0;
    font-weight: 600;
  }
  p {
    margin: 0;
    padding: 8px 14px 14px;
    line-height: 1.5;
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    padding: 8px 14px;
    border-top: 1px solid var(--border);
  }
  footer .btn:first-child {
    margin-right: auto;
  }
</style>
