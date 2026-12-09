<script>
  import { onMount, tick } from "svelte";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import { coreClient } from "$lib/coreClient";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import {
    mutationOutbox,
    mutationConfirmations,
  } from "$lib/mutationOutbox.js";
  import {
    enqueueTaskMove,
    taskMoveDraft,
    taskMoveTarget,
    isTaskMove,
  } from "$lib/taskMoveWork.js";
  import {
    beforeCardRefForInsert,
    boardPhasePeers,
  } from "$lib/workBoardDrag.js";
  import {
    dedupeWorkBySource,
    errorMessage,
    isNexusOwned,
    isSessionExpired,
    label,
    sourceLabel,
    workKey,
  } from "$lib/work/presentation.js";
  import {
    evidenceSuggestionsFrom,
    readableMoveError,
  } from "./initiativeMoves.js";

  /**
   * Moving initiatives between placements: the move itself (`moveTask`,
   * called by the board through the page), saved moves waiting for
   * confirmation, the evidence form a Done move needs, the notice a
   * confirmed move leaves (with Undo), and a move that failed. All in flow
   * above the list: a floating bar used to sit on top of whichever card was
   * under it.
   *
   * `evidenceFor` is bound so the page can hold its live re-reads while a
   * draft is open.
   *
   * @type {{
   *   records: any[],
   *   boards: any[],
   *   evidenceFor?: any,
   *   workspaceHref: (path: string) => string,
   *   loadBoards: () => Promise<void>,
   *   onConfirmed: () => void,
   *   onSignIn: () => void,
   * }}
   */
  let {
    records,
    boards,
    evidenceFor = $bindable(null),
    workspaceHref,
    loadBoards,
    onConfirmed,
    onSignIn,
  } = $props();

  let moveNotice = $state(null);
  let moveError = $state("");
  let moveSessionExpired = $state(false);
  // Cancelling the form must not drop the keyboard on the page body.
  function cancelEvidence() {
    const ref = evidenceFor?.work?.ref;
    evidenceFor = null;
    void tick().then(() => {
      if (!ref) return;
      document
        .querySelector(`[data-work-ref="${CSS.escape(ref)}"][tabindex="0"]`)
        ?.focus();
    });
  }
  let evidenceSuggestions = $state([]);
  let moveNoticeElement = $state(null);
  async function loadEvidenceSuggestions() {
    try {
      evidenceSuggestions = evidenceSuggestionsFrom(
        await coreClient.listArtifacts({ limit: 25 }),
      );
    } catch {
      evidenceSuggestions = [];
    }
  }
  let evidenceInput = $state(null);
  $effect(() => {
    if (evidenceFor && evidenceInput) evidenceInput.focus();
  });
  function setMoveNotice(notice, { pointer = false } = {}) {
    moveNotice = notice;
    // Keyboard moves land the caret on Undo. Pointer drops leave the board
    // alone — focusing the notice was scrolling the page.
    if (notice && !pointer) {
      void tick().then(() => moveNoticeElement?.focus());
    }
  }
  function boardToken(work) {
    return (
      boards.find((board) =>
        [board.id, board.ref, `board:${board.id}`].includes(
          work.board_ref || work.board_id,
        ),
      )?.updated_at || ""
    );
  }
  let savedMoves = $derived([
    ...$mutationOutbox.filter(isTaskMove),
    ...Object.values($mutationConfirmations)
      .filter(isTaskMove)
      .filter(
        (entry) => !$mutationOutbox.some((row) => row.target === entry.target),
      ),
  ]);
  let movePending = $derived(
    evidenceFor &&
      $mutationOutbox.some(
        (row) => row.target === taskMoveTarget(evidenceFor.work),
      ),
  );
  function restoreMove(value, reason) {
    evidenceFor = value;
    if (reason === "privacy") {
      moveError = "";
      moveNotice = null;
    }
  }
  async function rebaseMove() {
    const draft = evidenceFor;
    const scope = $localWorkScope;
    try {
      const result = await coreClient.getWork(
        draft.work.ref || workKey(draft.work),
        { summary: 1 },
      );
      const work = result.work;
      const board = isNexusOwned(work)
        ? await coreClient.getBoard(work.board_ref || work.board_id)
        : null;
      if (scope !== $localWorkScope || evidenceFor !== draft) return;
      evidenceFor = {
        ...draft,
        work,
        boardToken: (board?.board || board)?.updated_at || "",
        approved: false,
      };
      moveError = "";
    } catch (err) {
      if (scope === $localWorkScope && evidenceFor === draft)
        moveError = errorMessage(err);
    }
  }
  export async function moveTask(
    work,
    phase,
    { undo = false, index, pointer = false } = {},
  ) {
    moveError = "";
    moveSessionExpired = false;
    const key = workKey(work);
    const samePhase = (work.phase || "unknown") === phase;
    if ($mutationOutbox.some((entry) => entry.target === taskMoveTarget(work)))
      return;
    if (
      samePhase &&
      (!isNexusOwned(work) ||
        (!Number.isInteger(index) &&
          !Object.hasOwn(evidenceFor || {}, "beforeCardId")))
    )
      return;
    if (
      evidenceFor &&
      (evidenceFor.key !== key ||
        (evidenceFor.phase !== phase && evidenceFor.ref?.trim())) &&
      !$mutationOutbox.some(
        (entry) => entry.target === taskMoveTarget(evidenceFor.work),
      )
    ) {
      moveError = `Finish or discard the saved move for “${evidenceFor.work.title}” before choosing another move.`;
      return;
    }
    let draft =
      evidenceFor?.key === key
        ? {
            ...evidenceFor,
            phase,
            approved: evidenceFor.phase === phase && evidenceFor.approved,
          }
        : taskMoveDraft(work, phase, {
            key,
            ref: "",
            undo,
            pointer,
            boardToken: boardToken(work),
          });
    if (Number.isInteger(index))
      draft = {
        ...draft,
        beforeCardId: beforeCardRefForInsert(
          work,
          boardPhasePeers(dedupeWorkBySource(records).records, phase, key),
          index,
        ),
        pointer,
      };
    evidenceFor = draft;
    if (phase === "done" && !draft.ref?.trim()) {
      void loadEvidenceSuggestions();
      setMoveNotice(null);
      return;
    }
    if (!isNexusOwned(work) && !draft.approved) {
      if (
        !window.confirm(
          `Request moving “${work.title}” to ${label(phase)} at ${sourceLabel(work.source)}? This posts a note on the initiative.`,
        )
      )
        return;
      draft = { ...draft, approved: true };
    }
    draft = {
      ...draft,
      resolutionRefs: phase === "done" ? [draft.ref.trim()] : [],
    };
    evidenceFor = draft;
    try {
      await enqueueTaskMove(draft, {
        draftTarget: "tasks:move",
        href: workspaceHref("/initiatives?view=board"),
      });
      // Done keeps the evidence composer for retries and other tabs. Any other
      // sent move would otherwise block the next card with "Finish or discard
      // the saved move".
      if (phase !== "done") evidenceFor = null;
      setMoveNotice(
        { text: `Saved move to ${label(phase)}. Waiting for confirmation.` },
        { pointer },
      );
    } catch (err) {
      moveError = readableMoveError(errorMessage(err));
      moveSessionExpired = isSessionExpired(err);
    }
  }
  onMount(() => {
    const confirmedMove = (event) => {
      const entry = event.detail;
      if (entry?.scope !== $localWorkScope || !isTaskMove(entry)) return;
      const { work, phase, undo } = entry.draft;
      // The receipt confirms the write. The refreshed read supplies the current
      // phase, which may already have advanced since that receipt.
      onConfirmed();
      setMoveNotice(
        entry.operation === "cards.move"
          ? {
              text: `Moved “${work.title}” to ${label(phase)}.`,
              undo:
                undo || work.phase === phase
                  ? undefined
                  : async () => {
                      try {
                        const result = await coreClient.getWork(
                          work.ref || workKey(work),
                          { summary: 1 },
                        );
                        if (entry.scope !== $localWorkScope) return;
                        await loadBoards();
                        if (entry.scope !== $localWorkScope) return;
                        await moveTask(result.work, work.phase, { undo: true });
                      } catch (err) {
                        if (entry.scope === $localWorkScope)
                          moveError = errorMessage(err);
                      }
                    },
            }
          : {
              text: `Posted the move request on “${work.title}”.`,
            },
        { pointer: entry.draft.pointer },
      );
    };
    window.addEventListener("anx:mutation-confirmed", confirmedMove);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmedMove);
  });
</script>

<div
  use:durableForm={{
    target: "tasks:move",
    value: evidenceFor,
    read: () => evidenceFor,
    onRestore: restoreMove,
  }}
>
  {#each savedMoves as entry (entry.key)}
    <MutationSendStatus {entry} />
  {/each}
  {#if evidenceFor}
    <form
      class="pg-card flex flex-wrap items-end gap-2 px-3 py-2.5 text-sm"
      role="status"
      onsubmit={(event) => {
        event.preventDefault();
        void moveTask(evidenceFor.work, evidenceFor.phase);
      }}
    >
      <!-- A wide enough minimum that the buttons wrap below on a phone
           instead of squeezing the prompt and the field down to a few
           characters; the title comes from a source, so it can be one long
           token. -->
      {#if evidenceFor.phase === "done"}
        <label
          class="min-w-56 flex-1 text-xs text-secondary [overflow-wrap:anywhere]"
          >Marking “{evidenceFor.work.title}” done needs evidence. Ref of the
          artifact or event that proves it<input
            class="ui-input mt-1"
            bind:value={evidenceFor.ref}
            bind:this={evidenceInput}
            list="done-evidence-suggestions"
            placeholder="artifact:… or event:…"
          /></label
        >
        <datalist id="done-evidence-suggestions">
          {#each evidenceSuggestions as entry (entry.ref)}
            <option value={entry.ref}>{entry.title}</option>
          {/each}
        </datalist>
      {:else}
        <p>
          Saved move: “{evidenceFor.work.title}” to {label(evidenceFor.phase)}.
        </p>
      {/if}
      <button
        class="ui-btn-primary"
        type="submit"
        disabled={movePending ||
          (evidenceFor.phase === "done" && !evidenceFor.ref?.trim())}
        >{evidenceFor.phase === "done" ? "Mark done" : "Send move"}</button
      >
      <button
        class="ui-prose-link text-xs"
        type="button"
        onclick={cancelEvidence}>Discard draft</button
      >
      <button
        type="button"
        class="ui-prose-link text-xs"
        disabled={movePending}
        onclick={rebaseMove}>Use latest version</button
      >
    </form>
  {/if}
</div>
{#if moveNotice}
  <p
    class="pg-callout flex-wrap items-center outline-none"
    role="status"
    tabindex="-1"
    bind:this={moveNoticeElement}
    data-work-move-notice
  >
    <span class="min-w-0 flex-1">{moveNotice.text}</span>
    {#if moveNotice.undo}
      <button
        class="ui-prose-link text-xs"
        type="button"
        onclick={moveNotice.undo}>Undo</button
      >
    {/if}
    {#if moveNotice.href}
      <a class="ui-prose-link text-xs" href={moveNotice.href}
        >{moveNotice.hrefLabel || "Open in Inbox"}</a
      >
    {/if}
    <button
      class="ui-prose-link text-xs"
      type="button"
      onclick={() => setMoveNotice(null)}>Dismiss</button
    >
  </p>
{/if}
{#if moveError}
  <StateError
    message={moveError}
    onretry={moveSessionExpired ? onSignIn : undefined}
    retryLabel="Sign in again"
  />
{/if}
