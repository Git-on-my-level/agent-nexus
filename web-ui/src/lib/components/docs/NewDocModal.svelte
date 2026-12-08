<script>
  import { tick } from "svelte";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { formatShortcut } from "$lib/keyboardHints.js";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * The `New doc` dialog. The form is the same durable draft the list used
   * to show inline (`durableForm` on `target`), so a reload, a closed tab or
   * a failed send keeps every field; closing the dialog only hides it.
   * @type {{
   *   open: boolean,
   *   draft: { title: string, summary: string, content: string },
   *   target: string,
   *   creating?: boolean,
   *   saved?: boolean,
   *   error?: string,
   *   onRestore: (value: any) => void,
   *   onsubmit: () => void,
   *   onclose: () => void,
   * }}
   */
  let {
    open,
    draft = $bindable(),
    target,
    creating = false,
    saved = false,
    error = "",
    onRestore,
    onsubmit,
    onclose,
  } = $props();

  let titleEl = $state(/** @type {HTMLInputElement | null} */ (null));

  $effect(() => {
    if (!open) return;
    void tick().then(() => titleEl?.focus());
    function onKeydown(event) {
      if (event.key !== "Escape" || creating) return;
      // A menu or confirm opened above the dialog closes first.
      if (event.defaultPrevented) return;
      event.preventDefault();
      onclose();
    }
    window.document.addEventListener("keydown", onKeydown);
    return () => window.document.removeEventListener("keydown", onKeydown);
  });
</script>

{#if open}
  <div
    class="new-doc-backdrop"
    role="dialog"
    aria-modal="true"
    aria-labelledby="new-doc-title"
  >
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="new-doc-scrim ui-fade-in"
      onclick={() => !creating && onclose()}
    ></div>
    <form
      use:durableForm={{
        target,
        value: { ...draft },
        read: () => ({ ...draft }),
        onRestore,
      }}
      class="new-doc-panel ui-pop-in"
      data-anx-save-scope
      onsubmit={(e) => {
        e.preventDefault();
        onsubmit();
      }}
    >
      <header class="new-doc-head">
        <div class="min-w-0">
          <h2 id="new-doc-title" class="new-doc-heading">New document</h2>
          <p class="new-doc-hint">
            The title is saved with the first revision. You can edit the body
            and add revisions afterward.
          </p>
        </div>
        <button
          class="new-doc-close"
          type="button"
          aria-label="Close"
          onclick={onclose}
          disabled={creating}><Icon name="x" /></button
        >
      </header>

      <MutationSendStatus {target} />

      <div class="new-doc-fields">
        <label>
          <span class="new-doc-label"
            >Title <span class="text-danger-text">*</span></span
          >
          <input
            bind:this={titleEl}
            bind:value={draft.title}
            class="new-doc-input"
            placeholder="Document title"
            type="text"
          />
        </label>
        <label>
          <span class="new-doc-label">Summary</span>
          <textarea
            bind:value={draft.summary}
            class="new-doc-input resize-y"
            placeholder="Optional short description for lists and the doc header"
            rows="2"
          ></textarea>
        </label>
        <label>
          <span class="new-doc-label"
            >Head content (Markdown) <span class="text-danger-text">*</span
            ></span
          >
          <textarea
            bind:value={draft.content}
            class="new-doc-input is-mono resize-y"
            placeholder="# Document title&#10;&#10;Write your content here…"
            rows="10"
          ></textarea>
        </label>
      </div>

      {#if error}
        <p class="new-doc-error" role="alert">{error}</p>
      {/if}
      <footer class="new-doc-actions">
        <button class="ui-btn-secondary" onclick={onclose} type="button">
          Cancel
        </button>
        <button
          class="ui-btn-primary"
          disabled={creating || saved}
          type="submit"
          data-anx-save-shortcut
          aria-keyshortcuts="Meta+S Control+S"
          title={`Create doc (${formatShortcut("S")})`}
        >
          {creating ? "Creating…" : "Create doc"}
        </button>
      </footer>
    </form>
  </div>
{/if}

<style>
  .new-doc-backdrop {
    position: fixed;
    inset: 0;
    z-index: var(--z-modal);
    display: flex;
    align-items: flex-start;
    justify-content: center;
    padding: max(6vh, var(--space-16)) var(--space-16) var(--space-16);
  }
  .new-doc-scrim {
    position: absolute;
    inset: 0;
    background: var(--scrim);
  }
  .new-doc-panel {
    position: relative;
    width: 560px;
    max-width: 100%;
    max-height: calc(100dvh - 2 * var(--space-16));
    overflow-y: auto;
    padding: var(--space-20) var(--space-24);
    background: var(--bg-elevated);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-overlay);
  }
  .new-doc-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-12);
    margin-bottom: var(--space-16);
  }
  .new-doc-heading {
    font-family: var(--font-serif);
    font-size: var(--text-xl);
    font-weight: var(--weight-medium);
    letter-spacing: var(--tracking-tight);
    color: var(--text-primary);
  }
  .new-doc-hint {
    margin-top: var(--space-4);
    font-size: var(--text-sm);
    color: var(--text-secondary);
  }
  .new-doc-close {
    flex: none;
    padding: var(--space-4);
    border-radius: var(--radius-xs);
    color: var(--text-tertiary);
  }
  .new-doc-close:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .new-doc-fields {
    display: grid;
    gap: var(--space-14);
  }
  .new-doc-label {
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    color: var(--text-secondary);
  }
  .new-doc-input {
    display: block;
    width: 100%;
    margin-top: var(--space-4);
    padding: var(--space-6) var(--space-10);
    border: 1px solid var(--border-control);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: var(--text-sm);
  }
  .new-doc-input::placeholder {
    color: var(--text-tertiary);
  }
  .new-doc-input:focus {
    outline: none;
    border-color: var(--accent-border);
    box-shadow: 0 0 0 3px var(--focus-ring);
  }
  .new-doc-input.is-mono {
    font-family: var(--font-mono);
    line-height: var(--leading-prose);
  }
  .new-doc-error {
    margin-top: var(--space-12);
    padding: var(--space-6) var(--space-10);
    border-radius: var(--radius-md);
    background: var(--status-danger-bg);
    color: var(--status-danger);
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }
  .new-doc-actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-8);
    margin-top: var(--space-16);
  }
</style>
