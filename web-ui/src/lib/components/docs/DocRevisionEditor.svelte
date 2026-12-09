<script>
  import { get } from "svelte/store";
  import { onMount, untrack } from "svelte";
  import { page } from "$app/stores";
  import { durableForm } from "$lib/actions/durableForm.js";
  import DocumentMarkdownEditor from "$lib/components/DocumentMarkdownEditor.svelte";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import {
    editMutation,
    enqueueAuthoring,
    mutationOutbox,
  } from "$lib/mutationOutbox.js";

  /**
   * Edit mode: a new version of a text document, written in the Markdown
   * editor against the head it was opened on (`if_base_revision`). The
   * draft is durable (`target`); a conflict keeps the text and offers an
   * explicit rebase onto the latest version. `onClose` runs on cancel and
   * once the saved version is confirmed unchanged.
   * @type {{
   *   document: any,
   *   headRevision: any,
   *   target: string,
   *   loadLatest: () => Promise<{ document?: any, revision?: any }>,
   *   onLatest: (result: { document?: any, revision?: any }) => void,
   *   onClose: () => void,
   * }}
   */
  let { document, headRevision, target, loadLatest, onLatest, onClose } =
    $props();

  // Opened on the head the reader is looking at; a restored draft replaces it.
  let draft = $state(
    untrack(() => ({
      content: headRevision?.content ?? "",
      baseRevision: headRevision?.revision_id ?? "",
      contentType: headRevision?.content_type || "text",
      title: document?.title ?? "",
      originalTitle: document?.title ?? "",
    })),
  );
  let saving = $state(false);
  let error = $state("");
  const saved = $derived($mutationOutbox.find((e) => e.target === target));
  const dirty = $derived(draft.content !== (headRevision?.content ?? ""));

  const snapshot = () => ({ ...draft });
  function restore(value) {
    draft = {
      title: value?.title ?? "",
      originalTitle: value?.originalTitle ?? value?.title ?? "",
      content: value?.content ?? "",
      baseRevision: value?.baseRevision ?? "",
      contentType: value?.contentType ?? "text",
    };
  }

  onMount(() => {
    const confirmed = (event) => {
      const entry = event.detail;
      if (entry.scope !== get(localWorkScope) || entry.target !== target)
        return;
      if (!entry.result?.document) return;
      const unchanged =
        (!draft.content && !draft.baseRevision) ||
        JSON.stringify(snapshot()) === JSON.stringify(entry.draft);
      if (unchanged) onClose();
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmed);
  });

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
      draft = {
        ...draft,
        baseRevision: rev.revision_id,
        contentType: rev.content_type || "text",
      };
    } catch {
      error =
        "The latest version could not be loaded. Your content is still here.";
    }
  }

  async function save() {
    if (saving || saved) return;
    if (!draft.content.trim()) {
      error = "Content is required.";
      return;
    }
    if (!draft.baseRevision) {
      error = "Cannot determine base version. Please reload.";
      return;
    }
    saving = true;
    error = "";
    try {
      const docPatch = {};
      if (draft.title.trim() && draft.title.trim() !== draft.originalTitle) {
        docPatch.title = draft.title.trim();
      }
      await enqueueAuthoring({
        operation: "docs.revise",
        id: document.id,
        body: {
          content: draft.content.trim(),
          content_type: draft.contentType || "text",
          if_base_revision: draft.baseRevision,
          ...(Object.keys(docPatch).length ? { document: docPatch } : {}),
        },
        target,
        draft: snapshot(),
        href: $page.url.pathname,
        title: "Saved document version",
      });
    } catch {
      error =
        "Your version is still here. Review the saved work above, or copy it before closing this tab.";
    } finally {
      saving = false;
    }
  }
</script>

<div
  class="mt-4"
  use:durableForm={{
    target,
    value: snapshot(),
    read: snapshot,
    onRestore: restore,
  }}
>
  <MutationSendStatus {target} />
  <button
    type="button"
    class="ui-btn-secondary mb-2"
    disabled={saving || Boolean(saved && saved.state !== "attention")}
    onclick={useLatest}>Use latest version</button
  >
  <DocumentMarkdownEditor
    bind:value={draft.content}
    saving={saving || Boolean(saved)}
    saveError={error}
    {dirty}
    baseRevisionId={draft.baseRevision ?? ""}
    onsave={() => void save()}
    oncancel={() => {
      error = "";
      onClose();
    }}
  />
</div>
