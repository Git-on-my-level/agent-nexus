<script>
  import { onMount, untrack } from "svelte";
  import { get } from "svelte/store";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import {
    ANSWER_MAX,
    answeredAskId,
    draftFromEvent,
    draftProblem,
  } from "$lib/promoteRuling.js";
  import {
    applyRestoredPromoteDraft,
    loadPromoteDraft,
  } from "$lib/promoteRulingDraft.js";
  import {
    checkpointPromoteDraft,
    loadSupersededRuling,
    submitPromoteRuling,
  } from "$lib/promoteRulingSubmit.js";
  import PromoteRulingPreview from "./PromoteRulingPreview.svelte";
  import InlineAlert from "$lib/components/InlineAlert.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import Skeleton from "$lib/components/state/Skeleton.svelte";

  /**
   * `/decide/preferences?promote=<event_id>`: make an answered ask a
   * standing ruling. The event is the answer (its ask and chosen text fill
   * the form) or the ask itself (the answer is typed here). Saves with
   * `POST /rulings` through the shared immutable submit
   * (`promoteRulingSubmit.js`).
   *
   * @type {{
   *   eventId: string,
   *   answer?: string,
   *   client: { getEvent: (id: string) => Promise<any>, createStandingRuling: (body: any) => Promise<any>, listStandingRulings?: (filters: any) => Promise<any> },
   *   workspaceLabel?: string,
   *   inboxHref?: string,
   *   readOnly?: boolean,
   *   onDismiss: () => void,
   * }}
   */
  let {
    eventId,
    answer = "",
    client,
    workspaceLabel = "",
    inboxHref = "",
    readOnly = false,
    onDismiss,
  } = $props();

  let draft = $state(null);
  let pendingKey = $state("");
  let pendingBody = $state("");
  let loadState = $state("loading");
  let saving = $state(false);
  let failure = $state("");
  let saved = $state("");
  /** Which standing ruling this replaces (`loadSupersededRuling`). */
  let check = $state({ status: "loading" });
  const checks = { ticket: 0 };
  let requester = $state("");
  let requesterId = $state("");
  let alive = true;
  let loadTicket = 0;
  const problem = $derived(draft ? draftProblem(draft) : "");

  onMount(() => () => {
    alive = false;
  });

  function checkpoint() {
    if (!draft) return;
    void checkpointPromoteDraft(get(localWorkScope), draft, {
      pendingKey,
      pendingBody,
    });
  }

  async function load(id) {
    const ticket = ++loadTicket;
    loadState = "loading";
    pendingKey = "";
    pendingBody = "";
    try {
      const { event } = (await client.getEvent(id)) ?? {};
      const askId = answeredAskId(event);
      const ask = askId
        ? ((await client.getEvent(askId).catch(() => null))?.event ?? null)
        : null;
      const base = draftFromEvent(event, { ask, answer });
      if (!alive || ticket !== loadTicket) return;
      if (!base) {
        draft = null;
        loadState = "missing";
        return;
      }
      const restoredRaw = await loadPromoteDraft(
        get(localWorkScope),
        base.askRef,
      );
      if (!alive || ticket !== loadTicket) return;
      const restored = applyRestoredPromoteDraft(base, restoredRaw);
      draft = restored.draft;
      pendingKey = restored.idempotencyKey;
      pendingBody = restored.bodyKey;
      // Core keys a `not_a_decision` ruling by the ask's requester.
      // A response event's own actor is the human who answered, never the
      // requester: use the ask, or leave it unknown.
      const source = answeredAskId(event) ? ask : event;
      requesterId = String(
        source?.payload?.requester_actor_id || source?.actor_id || "",
      );
      requester = requesterId.replace(/^actor:/, "");
      loadState = "ready";
    } catch (error) {
      if (!alive || ticket !== loadTicket) return;
      loadState = error?.status === 404 ? "missing" : "failed";
    }
  }

  $effect(() => {
    if (eventId) void load(eventId);
  });

  // Core replaces a ruling with the same title, kind and requester, so the
  // answer depends on the kind chosen: check again whenever it changes.
  $effect(() => {
    if (!draft) return;
    // Only kind and question decide the match; typing the answer never
    // re-reads the list.
    const probe = { question: draft.question, kind: draft.kind };
    const asker = requesterId;
    untrack(() => {
      const ticket = ++checks.ticket;
      check = { status: "loading" };
      void loadSupersededRuling(client, probe, { requesterId: asker }).then(
        (result) => {
          if (alive && ticket === checks.ticket) check = result;
        },
      );
    });
  });

  async function submit(event) {
    event.preventDefault();
    if (!draft || saving || readOnly) return;
    // Freezes the wire body and key before the first await.
    const started = submitPromoteRuling({
      scope: get(localWorkScope),
      draft,
      pendingKey,
      pendingBody,
      send: (body) => client.createStandingRuling(body),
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
    if (outcome.status === "saved") saved = outcome.message;
    else if (outcome.status === "failed") failure = outcome.message;
  }
</script>

<section
  class="pg-group space-y-3 px-5 py-5"
  aria-labelledby="promote-ruling-title"
  data-promote-panel
>
  <div class="flex items-start justify-between gap-3">
    <h2 id="promote-ruling-title" class="m-0 text-body font-medium text-fg">
      Make an answer a standing ruling
    </h2>
    <button
      type="button"
      class="text-meta text-secondary underline"
      onclick={onDismiss}>{saved ? "Close" : "Cancel"}</button
    >
  </div>
  {#if saved}
    <Callout icon="check">
      {saved}
      {#snippet actions()}
        {#if inboxHref}<a class="ui-prose-link" href={inboxHref}
            >Back to Inbox</a
          >{/if}
      {/snippet}
    </Callout>
  {:else if loadState === "loading"}
    <div class="space-y-2" aria-busy="true" data-promote-loading>
      <span class="sr-only">Loading the ask…</span>
      <Skeleton rows={3} />
    </div>
  {:else if loadState === "missing"}
    <InlineAlert variant="warn"
      >This ask can’t be found, or you can no longer see it.</InlineAlert
    >
  {:else if loadState === "failed"}
    <InlineAlert>
      The ask couldn’t be loaded.
      <button type="button" class="ml-1 underline" onclick={() => load(eventId)}
        >Try again</button
      >
    </InlineAlert>
  {:else if draft}
    <form
      class="space-y-4"
      onsubmit={submit}
      oninput={checkpoint}
      onchange={checkpoint}
    >
      <p class="m-0 rounded-md bg-sunken px-3 py-2 text-meta">
        <span class="block text-micro text-tertiary">When an agent asks</span>
        <span class="text-fg" data-promote-question
          >{draft.question || "this question"}</span
        >
      </p>
      <PromoteRulingPreview
        {draft}
        workspace={workspaceLabel}
        {requester}
        {check}
      />
      <fieldset class="m-0 space-y-2 border-0 p-0">
        <legend class="mb-1 text-micro font-medium text-secondary"
          >The ruling</legend
        >
        <label class="flex items-start gap-2 text-meta">
          <input
            type="radio"
            class="mt-1"
            value="answer"
            bind:group={draft.kind}
            disabled={readOnly}
          />
          <span
            >Answer it the same way<span class="block text-micro text-secondary"
              >Every later ask with this title gets this answer.</span
            ></span
          >
        </label>
        <label class="flex items-start gap-2 text-meta">
          <input
            type="radio"
            class="mt-1"
            value="not_a_decision"
            bind:group={draft.kind}
            disabled={readOnly}
          />
          <span
            >It isn’t a decision<span class="block text-micro text-secondary"
              >Later asks like this from the same agent arrive as an FYI.</span
            ></span
          >
        </label>
      </fieldset>
      {#if draft.kind === "answer"}
        <label class="block space-y-1">
          <span class="block text-micro font-medium text-secondary">Answer</span
          >
          <textarea
            class="ui-input min-h-24 text-body"
            maxlength={ANSWER_MAX}
            readonly={readOnly}
            bind:value={draft.answer}
            data-promote-answer
          ></textarea>
        </label>
      {/if}
      {#if failure}<InlineAlert>{failure}</InlineAlert>{/if}
      {#if readOnly}
        <p class="m-0 text-micro text-tertiary">
          Only people can make a standing ruling.
        </p>
      {/if}
      <div class="flex justify-end gap-2">
        <button
          type="button"
          class="ui-btn-secondary max-lg:min-h-11"
          onclick={onDismiss}>Cancel</button
        >
        <button
          type="submit"
          class="ui-btn-primary max-lg:min-h-11"
          disabled={saving || readOnly || Boolean(problem)}
          data-promote-submit
          >{saving ? "Saving…" : "Make standing ruling"}</button
        >
      </div>
    </form>
  {/if}
</section>
