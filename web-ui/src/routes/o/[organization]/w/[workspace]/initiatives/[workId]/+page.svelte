<script>
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import { onMount } from "svelte";
  import { get } from "svelte/store";
  import { page } from "$app/stores";
  import { coreClient } from "$lib/coreClient";
  import {
    liveWorkspaceEvents,
    TASK_LIST_EVENT_TYPES,
  } from "$lib/liveWorkspaceEvents.js";
  import {
    authSessionReady,
    initializeAuthSession,
    isAuthenticated,
  } from "$lib/authSession";
  import { cacheWorkRecord, readWorkSnapshot } from "$lib/workCache.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import Skeleton from "$lib/components/state/Skeleton.svelte";
  import SignalBadge from "$lib/components/work/SignalBadge.svelte";
  import AnxRefPreview from "$lib/components/AnxRefPreview.svelte";
  import AnxRefChip from "$lib/components/AnxRefChip.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import InitiativeActivity from "$lib/components/initiative/InitiativeActivity.svelte";
  import InitiativeDecision from "$lib/components/initiative/InitiativeDecision.svelte";
  import InitiativeAside from "$lib/components/initiative/InitiativeAside.svelte";
  import InitiativeEvidence from "$lib/components/initiative/InitiativeEvidence.svelte";
  import InitiativeNext from "$lib/components/initiative/InitiativeNext.svelte";
  import InitiativeStatusLine from "$lib/components/initiative/InitiativeStatusLine.svelte";
  import { briefStore, mountBrief } from "$lib/briefStore.js";
  import {
    decisionsForInitiative,
    initiativeLine,
    findBriefRow,
  } from "$lib/brief.js";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import PlanView from "$lib/components/PlanView.svelte";
  import ProvenanceChip from "$lib/components/ProvenanceChip.svelte";
  import TaskParticipation from "$lib/components/participation/TaskParticipation.svelte";
  import {
    collectPageRefs,
    isChipRef,
    indexResolvedRefs,
    resolveRefsInBatches,
  } from "$lib/refResolve.js";
  import {
    workKey,
    errorMessage,
    workSourceKey,
  } from "$lib/work/presentation.js";
  import { workProse, workSummaryModel } from "$lib/workSummary.js";
  import { liveProvenance } from "$lib/reportProvenance.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  let work = $state(null),
    /**
     * True while `work` is the row the list already had rather than the card
     * read. The page renders it immediately — a title and a status beat a
     * spinner — and says so where it would otherwise claim a fact it has not
     * read yet.
     */
    workPartial = $state(false),
    observations = $state([]),
    nextCursor = $state(""),
    loading = $state(true),
    error = $state(""),
    notFound = $state(false),
    evidenceError = $state(""),
    notice = $state(""),
    refreshing = $state(false),
    ready = $state(false),
    plan = $state(null),
    planState = $state(null),
    planRefs = $state(new Map()),
    /**
     * When this page last read the computed plan.
     *
     * Core recomputes progress, health and the critical path on every read, so
     * the plan is live data — and the honest age to show a reader is the age of
     * the read, which only the client knows.
     */
    planReadAt = $state(""),
    /**
     * The summary the plan read returned.
     *
     * Core recomputes status, progress and the next step on every plan read,
     * so this is fresher than the one the card row carried; the header shows
     * whichever it has.
     */
    planSummary = $state(null),
    /**
     * Has a plan read answered for this card yet?
     *
     * `plan === null` cannot tell "this card has no plan" from "nothing has
     * come back yet", and the header read it as the second: after a plan was
     * cleared it fell back to the `plan_state` the card row happened to carry
     * and put the steps of a plan that is gone back on screen. A successful
     * read sets this, empty or not; a failed one leaves it, because a dropped
     * request is not news about the plan.
     */
    planLoaded = $state(false);
  /** Ticks so a relative age on screen does not go quietly out of date. */
  let now = $state(Date.now());
  let requestId = 0;
  /**
   * The newest read of this card's record, its plan, and the chips they name.
   *
   * `requestId` says which card is open, and a live event re-reading the card
   * already on screen never changes it — so two refreshes that overlapped both
   * passed it, and whichever *landed* last won. That is routinely the older
   * one, and with no Reload button nothing puts it right.
   *
   * One ticket covers all three writes, because they are one answer about one
   * card. Guarding the plan alone was not enough: an older `work.get` could
   * still land after a newer one and bring back the record — and with it the
   * `plan_state` and summary — of a plan that had since been cleared.
   */
  let readId = 0;
  /**
   * A ticket for one read of this card. It stops being live when the page
   * opens another card, or when a newer read of this one is issued.
   *
   * @returns {{live: () => boolean}}
   */
  function beginRead() {
    const card = requestId;
    const read = ++readId;
    return { live: () => card === requestId && read === readId };
  }
  let refPreview = $state();

  /**
   * This card's summary, as the one renderer every other surface uses.
   *
   * The Tasks table, the board, the Overview and this header all render
   * `WorkSummary` over this model, which is what keeps them from disagreeing
   * about the same card. The plan read's own summary wins when there is one,
   * because core recomputed it more recently than the card row did; the plan
   * state is merged in either way so the progress bar is drawn from the steps
   * this page has actually read.
   */
  let cardSummary = $derived.by(() => {
    if (!work) return null;
    return workSummaryModel(
      { ...work, plan_state: effectivePlanState },
      { now, summary: planSummary },
    );
  });
  /**
   * The card body, as prose.
   *
   * `summary=1` puts the computed object at `summary` and moves the prose to
   * `summary_text`. Reading `summary` directly rendered `[object Object]`
   * where the body should be.
   */
  let cardProse = $derived(workProse(work));
  /**
   * The computed plan state this page is reading.
   *
   * The plan read is the fresher of the two — core recomputes status, the
   * critical path and the next steps on every one — and the card row's copy
   * is what the page has until that lands. Once a read has answered, its
   * answer stands, "there is no plan" included: the row's copy is from
   * whenever the record was read, and falling back to it after a successful
   * empty read is what put a cleared plan's steps back on screen.
   */
  let effectivePlanState = $derived(
    planLoaded ? planState : (work?.plan_state ?? null),
  );
  /**
   * Every card this plan points at.
   *
   * A step's status is computed from the card behind it, and `card_moved` for
   * that card carries only *its* ref — so a page filtering the stream on its
   * own ref alone sat there with a step reading "In progress" minutes after
   * the card behind it was marked done. The set comes from the plan already in
   * memory, so matching an event against it costs nothing per event and reads
   * nothing extra.
   */
  let planCardRefs = $derived(
    new Set(
      (Array.isArray(plan?.steps) ? plan.steps : [])
        .map((step) => String(step?.ref ?? "").trim())
        .filter(Boolean),
    ),
  );

  /**
   * The plan and every ref the page is about to chip, in two reads: one plan,
   * one batch resolve. Chips never fetch for themselves, so a twenty-step plan
   * whose body also names six tasks is still two requests rather than
   * twenty-seven.
   *
   * Prose counts: the card body, the acceptance criteria and the blockers all
   * render through the shared markdown renderer now, and a `card:` written in
   * one of those is the same chip a plan step is.
   */
  /**
   * The plan read, issued at once rather than after `work.get`.
   *
   * It needs the card id, which the route already has, so waiting for the card
   * record only bought a second round trip. The plan is applied as soon as it
   * lands; the refs it names are resolved by `filePlan`, which does need the
   * card body to know what else to chip.
   */
  function loadPlanRequest(read, id) {
    return Promise.resolve()
      .then(() => coreClient.getCardPlan(id))
      .then((result) => {
        if (!read.live()) return null;
        const steps = Array.isArray(result?.plan?.steps)
          ? result.plan.steps
          : [];
        /*
         * Whatever came back is what is on screen, an empty plan included. A
         * plan whose steps were cleared, and a card that has none, both answer
         * successfully with no steps; keeping the previous ones left the page
         * drawing work the card no longer has. A read that *failed* is a
         * different thing and stays in the catch below.
         */
        plan = steps.length ? result.plan : null;
        planState = steps.length ? (result.plan_state ?? null) : null;
        planSummary =
          steps.length && result.summary && typeof result.summary === "object"
            ? result.summary
            : null;
        planReadAt = steps.length ? new Date().toISOString() : "";
        /*
         * Read, and answered — even when the answer is that there is no plan.
         * Everything downstream reads this rather than testing `plan` for
         * null, which cannot tell "this card has none" from "nothing has come
         * back yet" and so fell back to the card row's own stale copy.
         */
        planLoaded = true;
        return steps;
      })
      .catch(() => {
        /*
         * A read that failed is not a plan that is gone. Core answers a card
         * with no plan with a 200 and no steps, so this path is a real
         * failure — a dropped connection, a refused read — and blanking a
         * plan the page has already read and still believes would be the
         * wrong answer to it. What is on screen stays, and the steps it is
         * drawing are handed on so their chips are resolved with the rest of
         * the page rather than turning into "not found" because one request
         * did not land.
         */
        if (!read.live()) return null;
        return Array.isArray(plan?.steps) ? plan.steps : [];
      });
  }

  /**
   * Every ref the page is about to chip, in one batch resolve: the plan's
   * steps plus the prose. Chips never fetch for themselves, so a twenty-step
   * plan whose body also names six tasks is one request rather than
   * twenty-six.
   */
  async function filePlan(read, stepsPromise) {
    const steps = await stepsPromise;
    // `null` is a read another one has already overtaken: its steps are not
    // on screen, so resolving their refs would file chips for a plan nobody
    // is looking at over the ones that are.
    if (steps === null || !read.live()) return;
    const refs = collectPageRefs(
      [
        workProse(work),
        work?.next_action,
        work?.wake_condition,
        ...(work?.definition_of_done ?? []),
        ...(work?.blockers ?? []),
      ],
      {
        extraRefs: [
          ...steps.map((step) => step?.ref),
          ...(work?.relations ?? []).map((relation) => relation?.ref),
        ].filter(Boolean),
      },
    );
    if (!refs.length) return;
    try {
      const resolved = await resolveRefsInBatches(refs, (batch) =>
        coreClient.resolveRefs(batch),
      );
      if (read.live()) planRefs = resolved;
    } catch {
      // Chips fall back to "not found" rather than the plan failing to render.
      if (read.live()) planRefs = indexResolvedRefs({}, refs);
    }
  }
  const briefState = briefStore();
  let initiativeRef = $derived(`card:${workId}`);
  let briefRow = $derived(findBriefRow($briefState.data, initiativeRef));
  let briefParts = $derived(briefRow ? initiativeLine(briefRow, now) : []);
  let decisions = $derived(
    decisionsForInitiative($briefState.data, initiativeRef),
  );
  /**
   * Evidence refs arrive with the observations, after the plan's batch. They
   * are resolved here once, so a chip shows a title rather than an id.
   */
  $effect(() => {
    const refs = [];
    for (const observation of observations)
      for (const entry of observation?.evidence ?? [])
        if (entry?.ref && isChipRef(entry.ref) && !planRefs.has(entry.ref))
          refs.push(entry.ref);
    const wanted = [...new Set(refs)];
    if (!wanted.length) return;
    const card = requestId;
    resolveRefsInBatches(wanted, (batch) => coreClient.resolveRefs(batch))
      .then((resolved) => {
        if (card === requestId) planRefs = new Map([...planRefs, ...resolved]);
      })
      .catch(() => {});
  });
  let workspaceHref = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  let workId = $derived($page.params.workId);
  // Other tasks that mirror this same source item through another connection.
  // The Tasks table keeps one row per source item; the rest live here.
  let mirrors = $state([]);
  /** What every ref chip and markdown block on the page shares. */
  let chips = $derived({
    resolved: planRefs,
    organizationSlug: $page.params.organization,
    workspaceSlug: $page.params.workspace,
    onpreview: (model, anchor) => refPreview?.open(model, anchor),
    onpreviewclose: () => refPreview?.requestClose(),
  });
  $effect(() => {
    const id = workId;
    if (ready) void load(id);
  });
  async function load(id = workId) {
    const ticket = ++requestId;
    const read = beginRead();
    loading = true;
    error = "";
    notFound = false;
    evidenceError = "";
    refreshing = false;
    notice = "";
    observations = [];
    mirrors = [];
    nextCursor = "";
    plan = null;
    planState = null;
    planSummary = null;
    planRefs = new Map();
    planReadAt = "";
    planLoaded = false;

    /*
     * The row the list already had, painted before anything is requested. The
     * reader clicked a card whose title, status and owner were on screen a
     * moment ago; making them watch a spinner to see them again is the slowest
     * part of opening a card that is otherwise one request away.
     */
    const snapshot = readWorkSnapshot(id);
    work = snapshot?.work ?? null;
    workPartial = Boolean(snapshot && !snapshot.full);

    /*
     * Everything this page needs, started at once. The plan used to wait for
     * `work.get` to come back first, which turned one round trip into two in
     * sequence — it does not need the card record to be issued, only filed.
     */
    const planRead = loadPlanRequest(read, id);
    const results = await Promise.allSettled([
      // `summary=1`: core computes the shared summary only when asked.
      coreClient.getWork(id, { summary: 1 }),
      coreClient.listWorkObservations(id, { limit: 30 }),
    ]);
    if (ticket !== requestId) return;
    if (results[0].status === "fulfilled") {
      const record = results[0].value.work;
      /*
       * A live refresh issued while this load was in flight has already
       * answered with a newer record; this one is history and must not be
       * written over it. The reads it feeds still run — they are filed
       * against the same ticket and drop out on their own if it has moved.
       */
      if (read.live()) {
        work = record;
        workPartial = false;
      }
      if (!record) error = "The workspace did not return this initiative.";
      else {
        cacheWorkRecord(record);
        void loadMirrors(ticket, record);
        void filePlan(read, planRead);
      }
    } else if (read.live()) {
      error = errorMessage(results[0].reason);
      notFound = results[0].reason?.status === 404;
      // A failed read must not leave a list row on screen looking like one.
      work = null;
      workPartial = false;
    }
    if (results[1].status === "fulfilled") {
      observations = results[1].value.observations || [];
      nextCursor = results[1].value.next_cursor || "";
    } else evidenceError = errorMessage(results[1].reason);
    loading = false;
  }
  /**
   * The record and the plan, in place: a live change must not blank the page
   * the operator is reading.
   *
   * The plan is re-read here and not only on a full load because this page has
   * no Reload button any more. The plan is the page's lead content and the
   * thing an agent changes most — a step going from active to done is exactly
   * the event that just fired — so a live page that re-read only the card
   * record would keep drawing a plan it knew was stale.
   */
  async function refreshWorkRecord() {
    const read = beginRead();
    try {
      const result = await coreClient.getWork(workId, { summary: 1 });
      if (read.live() && result?.work) work = result.work;
    } catch {
      // The next change tries again.
    }
    if (!read.live()) return;
    void filePlan(read, loadPlanRequest(read, workId));
  }
  async function loadMirrors(ticket, loadedWork) {
    const key = workSourceKey(loadedWork);
    if (!key) return;
    try {
      const result = await coreClient.listWork({
        source: loadedWork.source.authority,
        limit: 200,
      });
      if (ticket !== requestId) return;
      mirrors = (Array.isArray(result?.work) ? result.work : []).filter(
        (other) =>
          workSourceKey(other) === key &&
          workKey(other) !== workKey(loadedWork),
      );
    } catch {
      // Fail soft: the disclosure is context, not the page.
    }
  }
  async function loadMore() {
    if (loading) return;
    const ticket = requestId;
    loading = true;
    evidenceError = "";
    try {
      const result = await coreClient.listWorkObservations(workId, {
        limit: 30,
        cursor: nextCursor,
      });
      if (ticket === requestId) {
        observations = [...observations, ...(result.observations || [])];
        nextCursor = result.next_cursor || "";
      }
    } catch (err) {
      if (ticket === requestId) evidenceError = errorMessage(err);
    } finally {
      if (ticket === requestId) loading = false;
    }
  }
  async function refresh() {
    refreshing = true;
    notice = "";
    const ticket = requestId;
    try {
      const result = await coreClient.requestWorkRefresh(workId);
      if (ticket !== requestId) return;
      work = { ...work, refresh: result.refresh };
      notice = `Refresh ${result.refresh?.state || "requested"}. Evidence changes only after a reader reports back.`;
    } catch (err) {
      if (ticket === requestId)
        evidenceError = `The check could not be requested: ${errorMessage(err)}`;
    } finally {
      if (ticket === requestId) refreshing = false;
    }
  }
  onMount(() => {
    let disposed = false;
    const stopBrief = mountBrief();
    // A move or assignment made elsewhere (the ⌘K palette, an agent, the
    // board) re-reads this task's record and its plan. Reader reports are
    // refreshed by "Check <source> now" and by re-opening the card.
    const stopLive = liveWorkspaceEvents({
      client: coreClient,
      types: TASK_LIST_EVENT_TYPES,
      filter: (event) => {
        if (!Array.isArray(event.refs)) return false;
        const own = work?.ref || workId;
        return event.refs.some((ref) => ref === own || planCardRefs.has(ref));
      },
      onChange: () => {
        if (ready && work) void refreshWorkRecord();
      },
    });
    /*
     * `initializeAuthSession` always re-reads `/auth/session`, so gating the
     * first card read on it put a whole round trip in front of every card
     * open — including one opened from a list the same session had just
     * loaded. When the session is already hydrated the page reads the card
     * now and lets the session refresh land behind it; only a cold page waits.
     */
    const sessionWarm = get(authSessionReady) && isAuthenticated();
    if (sessionWarm) ready = true;
    initializeAuthSession({
      fetchFn: globalThis.fetch.bind(globalThis),
      workspaceSlug: $page.params.workspace,
      authDriver: "work-detail",
    })
      .then(() => {
        if (!disposed) ready = true;
      })
      .catch((err) => {
        if (sessionWarm) return;
        error = errorMessage(err);
        loading = false;
      });
    const clock = window.setInterval(() => {
      now = Date.now();
    }, 60_000);
    return () => {
      disposed = true;
      requestId++;
      stopLive();
      stopBrief();
      window.clearInterval(clock);
    };
  });

  usePageTitle(() => `${work?.title || "Initiative"} · Agent Nexus`);
</script>

<WorkspacePageShell>
  <a
    class="w-fit text-xs text-secondary hover:text-primary"
    href={workspaceHref("/initiatives")}>← Initiatives</a
  >
  {#if error && notFound}
    <!-- A missing initiative is not an outage: retrying a 404 cannot help. -->
    <EmptyState
      icon="search"
      centered
      text="Initiative not found. It may have been removed, or this link points somewhere else."
    >
      {#snippet action()}
        <Button variant="primary" href={workspaceHref("/initiatives")}
          >Back to initiatives</Button
        >
      {/snippet}
    </EmptyState>
  {:else if error}<StateError
      title="Initiative unavailable"
      message={error}
      onretry={() => load()}
      retrying={loading}
    />{/if}
  {#if loading && !work}
    <!-- The header and first section in the places they will land. -->
    <div
      class="ui-skeleton-reveal max-w-[var(--measure)] space-y-3"
      aria-busy="true"
    >
      <p class="sr-only" role="status">Loading…</p>
      <div class="h-6 w-2/5 animate-pulse rounded bg-hover"></div>
      <div class="flex gap-1.5">
        <div class="h-4 w-20 animate-pulse rounded bg-hover"></div>
        <div class="h-4 w-24 animate-pulse rounded bg-hover"></div>
      </div>
      <Skeleton rows={4} class="pt-4" />
    </div>
  {/if}
  {#if work}
    <div class="pg-reading initiative-reading">
      <div class="pg-reading-main space-y-8">
        <PageHeader title={work.title || "Untitled initiative"} clamp>
          {#snippet subtitle()}
            <InitiativeStatusLine
              {briefRow}
              {briefParts}
              briefPending={!$briefState.data}
              partial={workPartial}
              dueAt={work.due_at}
              title={work.title}
              {now}
            />
          {/snippet}
          {#snippet actions()}<button
              class="ui-btn-secondary"
              type="button"
              title={work.ref}
              onclick={() => navigator.clipboard?.writeText(work.ref)}
              >Copy ref</button
            >{/snippet}
        </PageHeader>
        <MutationSendStatus target={`card:${workId}:assignment`} />
        <MutationSendStatus target={`task:${workId}:move`} />
        {#if cardProse}
          <!-- The description, once, collapsed. The plan below is the
               working view; this is only what the initiative was filed as. -->
          <details class="initiative-description" data-initiative-description>
            <summary>Description</summary>
            <MarkdownRenderer
              source={cardProse}
              class="pg-prose mt-2 [overflow-wrap:anywhere]"
              {...chips}
            />
          </details>
        {/if}
        {#if plan}
          <section data-initiative-plan>
            <div class="pg-section-head">
              <h2 class="pg-section-label">Plan</h2>
              <span class="pg-section-action">
                <ProvenanceChip
                  model={liveProvenance(
                    planReadAt,
                    { status: planReadAt ? "ok" : "loading" },
                    now,
                  )}
                />
              </span>
            </div>
            <div class="mt-3">
              <PlanView {plan} {planState} {...chips} />
            </div>
          </section>
        {/if}
        {#if work.definition_of_done?.length}
          <Section label="Done when">
            <ul class="pg-prose list-disc space-y-1 break-words pl-5">
              {#each work.definition_of_done as criterion}<li>
                  <MarkdownRenderer inline source={criterion} {...chips} />
                </li>{/each}
            </ul>
          </Section>
        {:else if !workPartial}
          <!-- Only once the card itself has been read: a list row does not
               carry acceptance criteria. -->
          <section class="flex justify-start" data-no-acceptance-criteria>
            <SignalBadge tone="warn">No acceptance criteria</SignalBadge>
          </section>
        {/if}
        <InitiativeNext
          {work}
          {plan}
          planState={effectivePlanState}
          summary={cardSummary}
          {chips}
        />
        <Section
          label="Open decisions"
          id="initiative-decisions"
          data-initiative-decisions
        >
          {#if decisions.length}
            <ul class="pg-list">
              {#each decisions as decision (decision.ref)}
                <li>
                  <InitiativeDecision {decision} {workspaceHref} {now} />
                </li>
              {/each}
            </ul>
          {:else if $briefState.error && !$briefState.data}
            <p class="pg-section-quiet" role="status">
              Decisions could not be read.
              <button
                class="ui-prose-link"
                type="button"
                onclick={() => briefState.refresh({ force: true })}
                >Retry</button
              >
            </p>
          {:else if !$briefState.data}
            <p class="pg-section-quiet" role="status">Loading decisions…</p>
          {:else}
            <p class="pg-section-quiet">Nothing waiting on you.</p>
          {/if}
        </Section>
        <!-- Nothing to report is not worth a line. -->
        <TaskParticipation
          tasks={[{ ref: work.ref || workId, title: work.title }]}
          {workspaceHref}
          hideWhenEmpty
        />
        <InitiativeActivity
          {observations}
          executions={work.executions}
          hasMore={Boolean(nextCursor)}
          {loading}
          onLoadMore={loadMore}
          {chips}
        />
        <InitiativeEvidence
          {work}
          {observations}
          {mirrors}
          {evidenceError}
          {notice}
          {refreshing}
          {workspaceHref}
          onRefresh={refresh}
          onRetry={() => load()}
          {chips}
        />
        {#if work.relations?.length}
          <Section label="Linked docs and refs" data-initiative-linked>
            <ul class="space-y-1 text-sm">
              {#each work.relations as relation}<li
                  class="flex flex-wrap items-center gap-x-2 break-words"
                >
                  <span class="text-secondary">{relation.kind}</span>
                  {#if relation.ref && isChipRef(relation.ref)}<AnxRefChip
                      refValue={relation.ref}
                      {...chips}
                    />{:else}<span
                      class="min-w-0 text-primary [overflow-wrap:anywhere]"
                      >{relation.ref}</span
                    >{/if}
                </li>{/each}
            </ul>
          </Section>
        {/if}
      </div>
      <InitiativeAside {work} />
    </div>
  {/if}
</WorkspacePageShell>
<!-- One preview layer for every chip on the page. -->
<AnxRefPreview bind:this={refPreview} />

<style>
  /* A collapsed rail keeps only its toggle, in a narrow column. */
  .initiative-reading:has(> :global([data-task-rail="collapsed"])) {
    grid-template-columns: minmax(0, var(--measure)) auto;
  }
  @media (max-width: 1099px) {
    .initiative-reading:has(> :global([data-task-rail="collapsed"])) {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .initiative-description > summary {
    width: fit-content;
    cursor: pointer;
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
    color: var(--text-secondary);
  }
  .initiative-description > summary:hover {
    color: var(--text-primary);
  }
</style>
