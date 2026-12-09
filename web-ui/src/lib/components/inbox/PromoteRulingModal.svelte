<script>
  import { onMount, untrack } from "svelte";
  import { get } from "svelte/store";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { canUseLocalWorkScope, localWorkScope } from "$lib/localWorkScope.js";
  import { localWorkEpoch } from "$lib/localWorkStore.js";
  import {
    ANSWER_MAX,
    draftProblem,
    promoteErrorCopy,
    promotedCopy,
    rulingRequest,
  } from "$lib/promoteRuling.js";
  import {
    applyRestoredPromoteDraft,
    clearConfirmedPromoteDraft,
    loadPromoteDraft,
    nextPromoteKey,
    promoteSnapshot,
    savePromoteDraft,
  } from "$lib/promoteRulingDraft.js";
  import InboxModal from "./InboxModal.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Make an answered ask a standing ruling, in place: later asks with the
   * same title get the same answer (or, for "not a decision", are filed as
   * an FYI). Saves with `POST /rulings` on the thread's workspace.
   *
   * @type {{
   *   rowKey: string,
   *   draft: import("$lib/promoteRuling.js").PromoteDraft,
   *   onClose: () => void,
   *   onSaved?: (ruling: any) => void,
   * }}
   */
  let { rowKey, draft: initial, onClose, onSaved } = $props();

  const { store } = inboxContext();

  // The form edits its own copy; the timeline's draft stays untouched.
  let draft = $state(untrack(() => ({ ...initial })));
  let pendingKey = $state("");
  let pendingBody = $state("");
  let dirty = false;
  let saving = $state(false);
  let failure = $state("");
  let alive = true;
  const problem = $derived(draftProblem(draft));
  const length = $derived([...String(draft.answer ?? "")].length);

  function workScope() {
    const wsKey = store.rowByKey?.(rowKey)?.workspaceKey;
    const wsScope = wsKey ? store.workspace?.(wsKey)?.scope : "";
    if (wsScope && canUseLocalWorkScope(wsScope)) return wsScope;
    return get(localWorkScope);
  }

  function checkpoint() {
    dirty = true;
    const scope = workScope();
    const snap = promoteSnapshot(draft, {
      idempotencyKey: pendingKey,
      bodyKey: pendingBody,
    });
    void savePromoteDraft(scope, draft.askRef, snap, localWorkEpoch(scope));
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

  async function submit(event) {
    event?.preventDefault();
    if (saving) return;
    if (problem) {
      failure = problem;
      return;
    }
    const client = store.clientFor(rowKey);
    if (!client?.createStandingRuling) {
      failure = "This workspace can’t save rulings from here.";
      return;
    }
    const scope = workScope();
    const epoch = localWorkEpoch(scope);
    const { key, bodyKey } = nextPromoteKey(draft, pendingKey, pendingBody);
    pendingKey = key;
    pendingBody = bodyKey;
    const submitted = promoteSnapshot(draft, {
      idempotencyKey: key,
      bodyKey,
    });
    saving = true;
    failure = "";
    try {
      await savePromoteDraft(scope, draft.askRef, submitted, epoch, {
        required: true,
      });
      if (!alive) return;
      const result = await client.createStandingRuling(
        rulingRequest(draft, key),
      );
      await clearConfirmedPromoteDraft(scope, draft.askRef, submitted, epoch);
      if (!alive) return;
      store.showToast(promotedCopy(result?.ruling, draft));
      onSaved?.(result?.ruling ?? null);
      onClose();
    } catch (error) {
      if (!alive) return;
      failure = promoteErrorCopy(error);
    } finally {
      saving = false;
    }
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
