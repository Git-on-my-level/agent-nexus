<script>
  import { onMount, untrack } from "svelte";
  import { get } from "svelte/store";
  import Icon from "$lib/components/ui/Icon.svelte";
  import PromoteRulingPreview from "$lib/components/decide/PromoteRulingPreview.svelte";
  import { canUseLocalWorkScope, localWorkScope } from "$lib/localWorkScope.js";
  import { ANSWER_MAX, draftProblem } from "$lib/promoteRuling.js";
  import {
    applyRestoredPromoteDraft,
    loadPromoteDraft,
  } from "$lib/promoteRulingDraft.js";
  import {
    checkpointPromoteDraft,
    loadSupersededRuling,
    submitPromoteRuling,
  } from "$lib/promoteRulingSubmit.js";
  import InboxModal from "./InboxModal.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Make an answered ask a standing ruling, in place: later asks with the
   * same title get the same answer (or, for "not a decision", are filed as
   * an FYI). Saves with `POST /rulings` on the thread's workspace through
   * the shared immutable submit (`promoteRulingSubmit.js`).
   *
   * @type {{
   *   rowKey: string,
   *   draft: import("$lib/promoteRuling.js").PromoteDraft,
   *   requester?: string,
   *   requesterId?: string,
   *   onClose: () => void,
   *   onSaved?: (ruling: any) => void,
   * }}
   */
  let {
    rowKey,
    draft: initial,
    requester = "",
    requesterId = "",
    onClose,
    onSaved,
  } = $props();

  const { store } = inboxContext();

  // The form edits its own copy; the timeline's draft stays untouched.
  let draft = $state(untrack(() => ({ ...initial })));
  let pendingKey = $state("");
  let pendingBody = $state("");
  let dirty = false;
  let saving = $state(false);
  let failure = $state("");
  /** Which standing ruling this replaces (`loadSupersededRuling`). */
  let check = $state({ status: "loading" });
  const checks = { ticket: 0 };
  let alive = true;
  const problem = $derived(draftProblem(draft));
  const length = $derived([...String(draft.answer ?? "")].length);
  const workspaceLabel = $derived.by(() => {
    const wsKey = store.rowByKey?.(rowKey)?.workspaceKey;
    return wsKey ? (store.workspace?.(wsKey)?.label ?? "") : "";
  });

  function workScope() {
    const wsKey = store.rowByKey?.(rowKey)?.workspaceKey;
    const wsScope = wsKey ? store.workspace?.(wsKey)?.scope : "";
    if (wsScope && canUseLocalWorkScope(wsScope)) return wsScope;
    return get(localWorkScope);
  }

  function checkpoint() {
    dirty = true;
    void checkpointPromoteDraft(workScope(), draft, {
      pendingKey,
      pendingBody,
    });
  }

  onMount(() => {
    const scope = workScope();
    const askRef = draft.askRef;
    void loadPromoteDraft(scope, askRef).then((saved) => {
      if (!alive || dirty || !saved) return;
      const restored = applyRestoredPromoteDraft(draft, saved);
      draft = restored.draft;
      pendingKey = restored.idempotencyKey;
      pendingBody = restored.bodyKey;
    });
    return () => {
      alive = false;
    };
  });

  // Core replaces a ruling with the same title, kind and requester, so the
  // answer depends on the kind chosen: check again whenever it changes.
  $effect(() => {
    // Only kind and question decide the match; typing the answer never
    // re-reads the list.
    const probe = { question: draft.question, kind: draft.kind };
    const asker = requesterId;
    untrack(() => {
      const ticket = ++checks.ticket;
      check = { status: "loading" };
      void loadSupersededRuling(store.clientFor?.(rowKey), probe, {
        requesterId: asker,
      }).then((result) => {
        if (alive && ticket === checks.ticket) check = result;
      });
    });
  });

  async function submit(event) {
    event?.preventDefault();
    if (saving) return;
    const client = store.clientFor(rowKey);
    const send = client?.createStandingRuling
      ? (body) => client.createStandingRuling(body)
      : null;
    // Freezes the wire body and key before the first await.
    const started = submitPromoteRuling({
      scope: workScope(),
      draft,
      pendingKey,
      pendingBody,
      send,
      alive: () => alive,
    });
    if (started.problem) {
      failure = started.problem;
      return;
    }
    failure = "";
    pendingKey = started.key;
    pendingBody = started.bodyKey;
    saving = true;
    const outcome = await started.outcome;
    saving = false;
    if (outcome.status === "saved") {
      store.showToast(outcome.message);
      onSaved?.(outcome.ruling);
      onClose();
    } else if (outcome.status === "failed") failure = outcome.message;
  }
</script>

<InboxModal
  title="Make this a standing ruling"
  sub="Agents check standing rulings before they ask, so this question stops coming back to you."
  {onClose}
>
  <form
    class="modal-body promote-form"
    id="nx-promote-form"
    onsubmit={submit}
    oninput={checkpoint}
    onchange={checkpoint}
    data-component="PromoteRulingModal"
  >
    <p class="promote-question">
      <span>When an agent asks</span>{draft.question || "this question"}
    </p>
    <PromoteRulingPreview
      {draft}
      workspace={workspaceLabel}
      {requester}
      {check}
    />
    <fieldset class="promote-kinds">
      <legend>The ruling</legend>
      <label class="promote-kind">
        <input type="radio" value="answer" bind:group={draft.kind} />
        <span
          >Answer it the same way<small
            >Every later ask with this title gets this answer.</small
          ></span
        >
      </label>
      <label class="promote-kind">
        <input type="radio" value="not_a_decision" bind:group={draft.kind} />
        <span
          >It isn’t a decision<small
            >Later asks like this from the same agent arrive as an FYI.</small
          ></span
        >
      </label>
    </fieldset>
    {#if draft.kind === "answer"}
      <div class="field">
        <label for="nx-promote-answer">Answer</label>
        <textarea
          class="input"
          id="nx-promote-answer"
          maxlength={ANSWER_MAX}
          data-autofocus
          bind:value={draft.answer}
        ></textarea>
        {#if length > ANSWER_MAX - 200}<span class="field-hint"
            >{length} of {ANSWER_MAX} characters</span
          >{/if}
      </div>
    {/if}
    {#if failure}<p class="promote-error" role="alert">{failure}</p>{/if}
  </form>
  {#snippet footer()}
    <button class="btn" type="button" onclick={onClose}>Cancel</button>
    <button
      class="btn btn-primary"
      type="submit"
      form="nx-promote-form"
      disabled={saving || Boolean(problem)}
      data-modal-submit
      data-promote-submit
    >
      <Icon name="book" />{saving ? "Saving…" : "Make standing ruling"}
    </button>
  {/snippet}
</InboxModal>
