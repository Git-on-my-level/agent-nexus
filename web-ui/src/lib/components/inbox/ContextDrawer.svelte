<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    actorRegistry,
    agentRegistry,
    lookupActorDisplayName,
    principalRegistry,
  } from "$lib/actorSession";
  import { mailboxLabel, rowKey } from "$lib/inboxThreadModel.js";
  import { actorName, rulingSummary } from "$lib/inboxContextModel.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Slide-over for the thread's initiative: status, owner, promise,
   * progress, evidence, sibling threads and the standing rulings that apply.
   * @type {{ open: boolean }}
   */
  let { open } = $props();

  const { store, links } = inboxContext();

  const ctx = $derived(store.detail?.context ?? null);
  const row = $derived(store.selectedRow);
  const ws = $derived(row ? store.workspace(row.workspaceKey) : null);
  const percent = $derived.by(() => {
    const p = ctx?.progress;
    if (typeof p === "number")
      return Math.max(
        0,
        Math.min(100, Math.round(p <= 1 && p > 0 ? p * 100 : p)),
      );
    if (p && Number(p.total) > 0)
      return Math.round((Number(p.done) / Number(p.total)) * 100);
    if (p && typeof p.percent === "number") return Math.round(p.percent);
    return null;
  });
  const asText = (v) =>
    typeof v === "string"
      ? v
      : String(v?.title || v?.label || v?.ref || v?.text || v?.summary || "");
  // Names, never raw `actor:…` ids: participants and the roster first,
  // then the workspace directory, then a humanized id.
  const people = $derived([
    ...(store.detail?.participants ?? []),
    ...(store.detail?.agents ?? []),
    ...(row ? store.agentsFor(row.workspaceKey) : []),
  ]);
  const lookup = (id) =>
    lookupActorDisplayName(
      id,
      $actorRegistry,
      $principalRegistry,
      $agentRegistry,
    );
  const owner = $derived(
    ctx?.owner ? actorName(ctx.owner, { people, lookup }) : "",
  );
  const rulings = $derived((ctx?.standing_rulings ?? []).map(rulingSummary));
  const warn = $derived(
    /risk|block|stuck|late/i.test(String(ctx?.state ?? "")),
  );
  let closeBtn = $state(null);
  let panel = $state(null);

  // Focus moves in on open and goes back to the opener on close, so Escape
  // or the scrim never strands the keyboard on an inert panel.
  $effect(() => {
    if (!open) return;
    const opener = document.activeElement;
    closeBtn?.focus({ preventScroll: true });
    return () => {
      if (opener instanceof HTMLElement && document.contains(opener))
        opener.focus({ preventScroll: true });
    };
  });

  /** Tab stays inside the drawer while it is open. */
  function onKeydown(event) {
    if (event.key !== "Tab" || !panel) return;
    const list = [...panel.querySelectorAll("button:not(:disabled), a[href]")];
    if (!list.length) return;
    const first = list[0];
    const last = list[list.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }

  function openSibling(t) {
    if (!row) return;
    store.drawer = false;
    store.resetView();
    store.select(rowKey(row.workspaceKey, t.thread_id));
  }
</script>

<div
  class="scrim"
  class:is-open={open}
  aria-hidden="true"
  onclick={() => (store.drawer = false)}
></div>
<div
  class="context-drawer"
  class:is-open={open}
  data-component="ContextDrawer"
  role="dialog"
  aria-modal="true"
  aria-label="Initiative context"
  aria-hidden={!open}
  inert={!open}
  tabindex="-1"
  bind:this={panel}
  onkeydown={onKeydown}
>
  {#if ctx}
    <div class="context-drawer-top">
      {#if store.workspaces.length > 1 && ws}
        <span class="ws-tag"
          ><i class="ws-dot" style="background: var(--ws-{ws.hue})"></i><span
            translate="no">{ws.label}</span
          ></span
        >
      {:else}
        <span>Initiative</span>
      {/if}
      <span class="spacer"></span>
      <button
        class="icon-btn"
        type="button"
        aria-label="Close"
        bind:this={closeBtn}
        onclick={() => (store.drawer = false)}><Icon name="x" /></button
      >
    </div>
    <div class="context-drawer-body">
      <h2 class="context-drawer-title">{ctx.title}</h2>
      <p class="context-drawer-meta">
        {#if ctx.state}<span class:tone-warn={warn}>{ctx.state}</span>{/if}
        {#if owner}<span class="sep">·</span><span translate="no">{owner}</span> owns
          it{/if}
      </p>
      {#if ctx.promise}<p class="context-drawer-meta">
          {asText(ctx.promise)}
        </p>{/if}
      {#if percent !== null}
        <div class="context-drawer-progress">
          <span class="progress" class:is-warn={warn}
            ><i style="width: {percent}%"></i></span
          >
          <span>{percent}% done</span>
        </div>
      {/if}
      {#if ctx.evidence?.length}
        <div class="context-drawer-section">
          <h3>Evidence</h3>
          {#each ctx.evidence as e, i (i)}
            {#if e?.url}
              <a
                class="context-item"
                href={e.url}
                target="_blank"
                rel="noopener noreferrer"
              >
                <span class="context-item-key">{asText(e)}</span>
                {#if e.note || e.detail}<span class="context-item-value"
                    >{e.note || e.detail}</span
                  >{/if}
              </a>
            {:else}
              <div class="context-item">
                <span class="context-item-key">{asText(e)}</span>
              </div>
            {/if}
          {/each}
        </div>
      {/if}
      <div class="context-drawer-section">
        <h3>Threads</h3>
        {#if ctx.sibling_threads?.length}
          {#each ctx.sibling_threads as t (t.thread_id)}
            <button
              class="context-item"
              type="button"
              onclick={() => openSibling(t)}
            >
              <span class="context-item-key is-wrap">{t.subject}</span>
              <span class="context-item-state">{mailboxLabel(t.mailbox)}</span>
            </button>
          {/each}
        {:else}
          <p class="context-drawer-meta">No other threads yet.</p>
        {/if}
      </div>
      {#if rulings.length}
        <div class="context-drawer-section" data-context-rulings>
          <h3>Standing rulings</h3>
          {#each rulings as r, i (r.ref || i)}
            {#if links.subject && r.ref}
              <a
                class="context-item is-ruling"
                href={links.subject(r.ref, row?.workspaceKey)}
                title={r.ref}
              >
                <span class="context-item-key is-wrap"
                  >{r.question || r.answer || "Standing ruling"}</span
                >
                {#if r.question && r.answer}<span class="context-item-value"
                    >{r.answer}</span
                  >{/if}
              </a>
            {:else}
              <div class="context-item is-ruling" title={r.ref}>
                <span class="context-item-key is-wrap"
                  >{r.question || r.answer || "Standing ruling"}</span
                >
                {#if r.question && r.answer}<span class="context-item-value"
                    >{r.answer}</span
                  >{/if}
              </div>
            {/if}
          {/each}
        </div>
      {/if}
      {#if links.subject && ctx.ref}
        <div class="context-drawer-section">
          <a class="btn btn-sm" href={links.subject(ctx.ref, row?.workspaceKey)}
            ><Icon name="layers" />Open initiative</a
          >
        </div>
      {/if}
    </div>
  {/if}
</div>
