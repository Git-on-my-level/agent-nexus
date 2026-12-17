<script>
  import { get } from "svelte/store";
  import { onMount, tick } from "svelte";
  import { page } from "$app/stores";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { inlineEditEscape } from "$lib/actions/inlineEditEscape.js";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import {
    editMutation,
    enqueueAuthoring,
    mutationOutbox,
  } from "$lib/mutationOutbox.js";

  /**
   * The document title as a serif H1 with Notion-style click-to-rename.
   * The title is not patchable via docs.patch, so a rename appends a
   * revision carrying the unchanged head body plus the new title. The draft
   * is durable (`target`): a failed or offline rename keeps the text.
   * `onLatest` receives a freshly read `{ document, revision }` when the
   * reader asks to rebase onto the latest version.
   * @type {{
   *   document: any,
   *   title: string,
   *   headRevision: any,
   *   fallbackContent?: string,
   *   canEdit: boolean,
   *   target: string,
   *   loadLatest: () => Promise<{ document?: any, revision?: any }>,
   *   onLatest: (result: { document?: any, revision?: any }) => void,
   * }}
   */
  let {
    document,
    title,
    headRevision,
    fallbackContent = "",
    canEdit,
    target,
    loadLatest,
    onLatest,
  } = $props();

  let editing = $state(false);
  let draft = $state("");
  let base = $state(null);
  let busy = $state(false);
  let error = $state("");
  let inputEl = $state(/** @type {HTMLInputElement | null} */ (null));
  const saved = $derived($mutationOutbox.find((e) => e.target === target));

  const snapshot = () => ({ text: draft, base });
  function restore(value) {
    draft = value?.text ?? "";
    base = value?.base ?? null;
  }

  onMount(() => {
    const confirmed = (event) => {
      const entry = event.detail;
      if (entry.scope !== get(localWorkScope) || entry.target !== target)
        return;
      if (!entry.result?.document) return;
      const unchanged =
        (!draft && !base) ||
        JSON.stringify(snapshot()) === JSON.stringify(entry.draft);
      if (unchanged) editing = false;
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmed);
  });

  function start() {
    if (!canEdit || busy || saved) return;
    error = "";
    if (!draft.trim()) draft = String(document?.title ?? "").trim();
    if (!base)
      base = {
        revision: headRevision?.revision_id,
        content: headRevision?.content ?? fallbackContent,
        contentType: headRevision?.content_type || "text",
      };
    editing = true;
    void tick().then(() => {
      inputEl?.focus();
      inputEl?.select();
    });
  }

  function cancel() {
    editing = false;
    error = "";
  }

  async function useLatest() {
    const scope = get(localWorkScope),
      id = document.id;
    if (saved && saved.state !== "attention") return;
    try {
      if (saved) await editMutation(saved.key);
      const result = await loadLatest();
      if (scope !== get(localWorkScope) || id !== document?.id) return;
      onLatest(result);
      const rev = result.revision ?? headRevision;
      base = {
        revision: rev.revision_id,
        content: rev.content,
        contentType: rev.content_type || "text",
      };
    } catch {
      error =
        "The latest version could not be loaded. Your title is still here.";
    }
  }

  async function commit() {
    if (!editing || busy || saved) return;
    const next = draft.trim();
    if (!next || next === String(document?.title ?? "").trim()) {
      cancel();
      return;
    }
    if (!base?.revision) {
      error = "Cannot rename: missing base version. Please reload.";
      return;
    }
    busy = true;
    error = "";
    try {
      await enqueueAuthoring({
        operation: "docs.revise",
        id: document.id,
        body: {
          content: base.content,
          content_type: base.contentType,
          if_base_revision: base.revision,
          document: { title: next },
        },
        target,
        draft: snapshot(),
        href: $page.url.pathname,
        title: "Saved document title",
      });
    } catch {
      error =
        "Your title is still here. Review the saved work above, or copy it before closing this tab.";
    } finally {
      busy = false;
    }
  }
</script>

<div
  class="doc-title"
  use:durableForm={{
    target,
    value: snapshot(),
    read: snapshot,
    onRestore: restore,
  }}
>
  <MutationSendStatus {target} />
  {#if editing}
    <button
      type="button"
      class="ui-btn-secondary mb-2"
      disabled={busy || Boolean(saved && saved.state !== "attention")}
      onclick={useLatest}>Use latest version</button
    >
    <input
      bind:this={inputEl}
      bind:value={draft}
      class="doc-title-text doc-title-input"
      placeholder="Untitled document"
      aria-label="Document title"
      onkeydown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          void commit();
        }
      }}
      onblur={() => void commit()}
      use:inlineEditEscape={{ onRevert: cancel }}
    />
  {:else if canEdit}
    <button
      type="button"
      class="doc-title-btn"
      onclick={start}
      aria-label="Rename document"
      title="Rename document"
    >
      <h1 class="doc-title-text">{title}</h1>
      <span class="doc-title-glyph" class:is-busy={busy} data-export-omit>
        <Icon name={busy ? "run" : "compose"} />
      </span>
    </button>
  {:else}
    <h1 class="doc-title-text">{title}</h1>
  {/if}
  {#if error}
    <p class="doc-title-error" role="alert">{error}</p>
  {/if}
</div>

<style>
  .doc-title-text {
    min-width: 0;
    font-family: var(--font-serif);
    font-size: var(--text-2xl);
    font-weight: var(--weight-medium);
    line-height: var(--leading-tight);
    letter-spacing: var(--tracking-tight);
    color: var(--text-primary);
    overflow-wrap: anywhere;
  }
  .doc-title-input {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    outline: none;
  }
  .doc-title-input::placeholder {
    color: var(--text-tertiary);
  }
  .doc-title-btn {
    display: flex;
    max-width: 100%;
    align-items: center;
    gap: var(--space-8);
    margin-left: calc(-1 * var(--space-6));
    padding: var(--space-2) var(--space-6);
    border-radius: var(--radius-sm);
    text-align: left;
    transition: background-color var(--dur-1);
  }
  .doc-title-btn:hover {
    background: var(--bg-hover);
  }
  .doc-title-glyph {
    flex: none;
    color: var(--text-tertiary);
    opacity: 0;
    transition: opacity var(--dur-1);
  }
  .doc-title-btn:hover .doc-title-glyph,
  .doc-title-btn:focus-visible .doc-title-glyph,
  .doc-title-glyph.is-busy {
    opacity: 1;
  }
  .doc-title-glyph.is-busy :global(svg) {
    animation: doc-title-spin 0.9s linear infinite;
  }
  @keyframes doc-title-spin {
    to {
      transform: rotate(360deg);
    }
  }
  .doc-title-error {
    margin-top: var(--space-4);
    font-size: var(--text-xs);
    color: var(--status-danger);
    overflow-wrap: anywhere;
  }
</style>
