<script>
  import { untrack } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    ANSWER_MAX,
    draftProblem,
    promoteErrorCopy,
    promotedCopy,
    rulingRequest,
  } from "$lib/promoteRuling.js";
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
  let saving = $state(false);
  let failure = $state("");
  const problem = $derived(draftProblem(draft));
  const length = $derived([...String(draft.answer ?? "")].length);

  async function submit(event) {
    event?.preventDefault();
    if (saving) return;
    if (problem) {
      failure = problem;
      return;
    }
    const client = store.clientFor(rowKey);
    if (!client?.createRuling) {
      failure = "This workspace can’t save rulings from here.";
      return;
    }
    saving = true;
    failure = "";
    try {
      const result = await client.createRuling(rulingRequest(draft));
      store.showToast(promotedCopy(result?.ruling, draft));
      onSaved?.(result?.ruling ?? null);
      onClose();
    } catch (error) {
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
