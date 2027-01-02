<script>
  import AskVisuals from "./AskVisuals.svelte";
  import Assurance from "./Assurance.svelte";
  import AskAttachments from "./AskAttachments.svelte";
  import AskChecklist from "./AskChecklist.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";
  import { upcomingLabel } from "$lib/time/inboxTime.js";
  import { followThroughNotice } from "$lib/inboxFollowThrough.js";
  import {
    decisionNote,
    draftExcerpt,
    isDraftDetached,
    setDraftDetached,
  } from "$lib/decisionDraftNote.svelte.js";
  import {
    echoesSubject,
    initials,
    isOpenProposal,
    proposalVerb,
    splitRowKey,
    stampTime,
  } from "$lib/inboxThreadModel.js";
  import {
    HANDOFF_ACTION,
    chosenOptionIndex,
    decisionOptions,
    expiryOf,
    isCoreAction,
    loopFacts,
    otherPaths,
    reversibilityPill,
    withdrawnReason,
  } from "$lib/inboxDecisionModel.js";
  import DecisionBanner from "./DecisionBanner.svelte";
  import DecisionContext from "./DecisionContext.svelte";
  import DecisionLinks from "./DecisionLinks.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * One proposal: title, context (situation, impact, recommendation,
   * stakes, deadline), the loops or work it is about, then the options as a
   * radiogroup. The recommended option is tinted and says why; an option's
   * consequence reads under it. A pick seals with a spring check and the
   * others recede. A Core action ("Executed directly") moves the thread to
   * Done; "Hand off to agent" asks which agent first. A superseded proposal
   * folds to one quiet struck-through line that expands on demand.
   *
   * @type {{
   *   entry: any,
   *   rowKey: string,
   *   now: number,
   *   continued?: boolean,
   *   decision?: any,
   *   organizationSlug?: string,
   *   workspaceSlug?: string,
   *   optionsEl?: HTMLElement | null,
   *   showHost?: boolean,
   *   subject?: string,
   *   peers?: Map<string, string> | null,
   *   owner?: any,
   * }}
   */
  let {
    entry,
    rowKey,
    now,
    continued = false,
    decision = null,
    organizationSlug = "",
    workspaceSlug = "",
    optionsEl = $bindable(null),
    showHost = true,
    /** The thread's subject; a title that only repeats it is not drawn. */
    subject = "",
    /** Host labels from `compactHostLabels`, so bylines stay distinct. */
    peers = null,
    /** The thread's owning agent, whose presence decides follow-through. */
    owner = null,
  } = $props();

  const who = $derived(parseAgentIdentity(entry.actor ?? {}));

  const { store, actions, HandoffPicker, LoopFactsCard, links } =
    inboxContext();

  const workspaceKey = $derived(splitRowKey(rowKey).workspaceKey);
  const superseded = $derived(Boolean(entry.superseded_by));
  const options = $derived(decisionOptions(entry));
  const choices = $derived(options.length || (entry.items?.length ?? 0));
  const paths = $derived(otherPaths(entry, options));
  const facts = $derived(LoopFactsCard ? loopFacts(entry) : []);
  const core = $derived(isCoreAction(entry));
  const withdrawn = $derived(entry.status === "withdrawn");
  const reason = $derived(withdrawnReason(entry));
  const held = $derived(store.picks[entry.id]);
  const open = $derived(isOpenProposal(entry) && held === undefined);
  const chosenIndex = $derived(
    held !== undefined
      ? held
      : decision
        ? chosenOptionIndex(options, decision)
        : -1,
  );
  const decided = $derived(!open);
  const optionRows = $derived(
    options.map((option, index) => ({
      option,
      chosen: chosenIndex === index,
      reversibility: reversibilityPill(option),
    })),
  );
  const expiry = $derived(
    open ? expiryOf(entry, store.rowByKey(rowKey), now) : null,
  );
  const sealing = $derived(store.justPicked === entry.id);
  // Before the click, say when no live agent will act on the answer.
  const followThrough = $derived(
    open ? followThroughNotice(entry, owner) : null,
  );
  const banner = $derived(
    store.banner?.key === rowKey && store.banner?.proposalId === entry.id
      ? store.banner
      : null,
  );
  const handoff = $derived(
    open ? options.find((o) => o.action === HANDOFF_ACTION) : null,
  );
  const handoffOpen = $derived(
    Boolean(handoff) && store.handoffAsk === entry.id,
  );
  const refHref = $derived(
    links.subject ? (ref) => links.subject(ref, workspaceKey) : null,
  );
  // A reply draft on this thread rides along with a pick as its note; say so
  // before the click, and let the reader send the choice alone instead.
  const draftText = $derived(String(store.drafts[rowKey] ?? "").trim());
  const draftDetached = $derived(isDraftDetached(rowKey, entry.id));
  const excerpt = $derived(draftExcerpt(draftText));
  const note = () => decisionNote(rowKey, entry.id, store.drafts[rowKey]);
  let expanded = $state(false);
  let ownOptions = $state(null);
  // Only the open proposal drives the jump chip and number-key guard.
  $effect(() => {
    if (open && ownOptions) optionsEl = ownOptions;
  });
  $effect(() => {
    if (handoffOpen && workspaceKey) void store.ensureAllAgents(workspaceKey);
  });

  function choose(index) {
    if (!open) return;
    void actions.pick(rowKey, entry, index, options[index], note());
  }

  /** Arrow keys walk the options, as a radiogroup promises. */
  function onOptionsKeydown(event) {
    const step = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[
      event.key
    ];
    if (!step || event.metaKey || event.ctrlKey || event.altKey) return;
    const list = [
      ...(ownOptions?.querySelectorAll('[role="radio"]:not(:disabled)') ?? []),
    ];
    const at = list.indexOf(document.activeElement);
    if (at < 0) return;
    event.preventDefault();
    list[(at + step + list.length) % list.length].focus();
  }

  function handOff(id, name) {
    if (!handoff) return;
    void actions.pick(rowKey, entry, handoff.index, handoff, note(), {
      handoffActorId: id,
      handoffName: name,
    });
  }
</script>

{#snippet byline(verb)}
  <div class="byline">
    <span class="avatar" aria-hidden="true"
      >{initials(who.name).slice(0, 1)}</span
    >
    <span class="byline-who" translate="no" title={who.full}>{who.name}</span>
    {#if showHost && who.host}<span class="byline-host"
        ><HostTag host={who.host} display={who.hostLabel} {peers} /></span
      >{/if}
    <span class="byline-what">{verb}</span>
    <time datetime={entry.created_at}>{stampTime(entry.created_at, now)}</time>
  </div>
{/snippet}

{#if superseded}
  <section class="decision is-superseded" data-component="DecisionBlock">
    <button
      class="summary-fold"
      type="button"
      aria-expanded={expanded}
      onclick={() => (expanded = !expanded)}
    >
      <span class="summary-fold-text"
        ><s>{entry.title}</s>
        <span class="decision-note">Replaced by a revised proposal.</span></span
      >
      <span class="summary-fold-toggle"
        >{expanded ? "Hide" : "Show"}<Icon
          name={expanded ? "chevU" : "chevD"}
        /></span
      >
    </button>
    {#if expanded}
      {@render byline(proposalVerb(entry))}
      <h3 class="decision-title">{entry.title}</h3>
      {#if entry.situation}<div class="prose">
          <MarkdownRenderer
            source={entry.situation}
            {organizationSlug}
            {workspaceSlug}
          />
        </div>{/if}
    {/if}
  </section>
{:else}
  <section
    class={[
      "decision",
      open ? "is-open" : "is-decided",
      {
        "is-continued": continued,
        "is-withdrawn": withdrawn,
      },
    ]}
    id="decision-{entry.id}"
    data-component="DecisionBlock"
    data-execution-mode={entry.execution_mode || undefined}
    aria-label="Proposal"
  >
    {#if !continued}{@render byline(proposalVerb(entry))}{/if}
    {#if !echoesSubject(entry.title, subject)}
      <h3 class="decision-title">{entry.title}</h3>
    {/if}
    {#if withdrawn}
      <p class="decision-withdrawn" role="note" data-withdrawn-reason>
        <Icon name="undo" /><span
          ><b>Withdrawn</b>{#if reason}<span class="sep">·</span
            >{reason}{/if}</span
        >
      </p>
    {/if}
    <Assurance {entry} />
    <DecisionContext
      {entry}
      {now}
      {open}
      {subject}
      recommendationOnOption={options.some((o) => o.recommended)}
      {organizationSlug}
      {workspaceSlug}
    />
    {#if Array.isArray(entry.visuals) && entry.visuals.length}
      <AskVisuals visuals={entry.visuals} {now} />
    {/if}
    <AskAttachments {entry} {rowKey} />
    {#if facts.length}
      <div class="loop-facts" data-loop-facts>
        {#each facts as fact (fact.ref || fact.title)}
          <LoopFactsCard
            {fact}
            href={fact.ref && refHref ? refHref(fact.ref) : ""}
          />
        {/each}
      </div>
    {/if}
    <DecisionLinks
      {entry}
      {refHref}
      skip={facts.map((f) => f.ref)}
      dashboardHref={links.dashboard}
      workspace={store.rowByKey(rowKey)?.workspace_id ?? workspaceKey}
    />
    {#if open && core && options.length}
      <p class="decision-core-hint" data-core-action-hint>
        <Icon name="check" /><span>Executed directly — moves to Done</span>
      </p>
    {/if}
    {#if followThrough && choices}
      <p
        class={["decision-follow-through", { "is-warn": followThrough.tone === "warn" }]}
        role="note"
        data-follow-through={followThrough.state}
      >
        <Icon name={followThrough.state === "offline" ? "plug" : "info"} /><span
          >{followThrough.text}</span
        >
      </p>
    {/if}
    {#if expiry?.expired}
      <p class="decision-expired" role="note" data-ask-expired>
        <Icon name="alert" /><span
          ><b
            >Expired{#if expiry.at}{" "}<time
                datetime={expiry.at}
                title={formatAbsoluteDateTime(expiry.at)}
                >{stampTime(expiry.at, now)}</time
              >{/if} — not approved.</b
          > No answer was recorded, and the agent may have moved on. You can still
          answer.</span
        >
      </p>
    {:else if expiry}
      <p class="decision-standing" data-ask-expires>
        <Icon name="clock" /><span title={formatAbsoluteDateTime(expiry.at)}
          >Expires {upcomingLabel(Date.parse(expiry.at), now)}</span
        >
      </p>
    {/if}
    {#if entry.items?.length > 0}
      <AskChecklist {entry} {rowKey} {open} {decision} {note} />
    {/if}
    {#if options.length}
      <div
        class="decision-options"
        role="radiogroup"
        aria-label="Options"
        tabindex="-1"
        bind:this={ownOptions}
        onkeydown={onOptionsKeydown}
      >
        {#each optionRows as { option: o, chosen, reversibility }, i (i)}
          <button
            class={[
              "decision-option",
              {
                "is-recommended": o.recommended && !decided,
                "is-chosen": chosen,
                "is-sealing": chosen && sealing,
                "is-dim": decided && !chosen,
                "is-dimming": decided && !chosen && sealing,
                "is-pending": handoffOpen && o.action === HANDOFF_ACTION,
              },
            ]}
            type="button"
            role="radio"
            aria-checked={chosen}
            disabled={decided}
            title={decided ? undefined : `Press ${i + 1} to choose`}
            data-option-action={o.action || undefined}
            onclick={() => choose(i)}
          >
            <span class="option-radio"
              ><svg viewBox="0 0 16 16" aria-hidden="true"
                ><path pathLength="1" d="M3.8 8.4l2.9 2.9 5.5-6.1" /></svg
              ></span
            >
            <span class="option-body">
              <span class="option-label"
                >{o.label}{#if o.recommended && !decided}<span
                    class="option-recommended"
                    ><Icon name="check" />Recommended</span
                  >{/if}{#if reversibility && !decided}<span
                    class={[
                      "option-reversibility",
                      {
                        "tone-danger": reversibility.tone === "danger",
                      },
                    ]}
                    data-option-reversibility>{reversibility.text}</span
                  >{/if}</span
              >
              {#if o.detail}<span class="option-detail">{o.detail}</span>{/if}
              {#if o.why && o.recommended && !decided}<span
                  class="option-why"
                  data-option-why>{o.why}</span
                >{/if}
              {#if o.consequence && !decided}<span
                  class="option-consequence"
                  data-option-consequence
                  ><Icon name="arrowR" />{o.consequence}</span
                >{/if}
            </span>
          </button>
        {/each}
      </div>
    {/if}
    {#if open && choices && draftText}
      <p
        class={["decision-draft", { "is-detached": draftDetached }]}
        data-decision-draft={draftDetached ? "detached" : "attached"}
      >
        <Icon name={draftDetached ? "reply" : "comment"} />
        {#if draftDetached}
          <span class="decision-draft-text"
            >Your draft stays in the reply box</span
          >
          <button
            type="button"
            class="decision-draft-action"
            onclick={() => setDraftDetached(rowKey, entry.id, false)}
            data-decision-draft-attach>Attach</button
          >
        {:else}
          <span class="decision-draft-text"
            ><b>Includes your draft</b><span class="sep">·</span><q
              data-decision-draft-excerpt>{excerpt}</q
            ></span
          >
          <button
            type="button"
            class="decision-draft-action"
            onclick={() => setDraftDetached(rowKey, entry.id, true)}
            aria-label="Detach your draft and send the choice alone"
            data-decision-draft-detach>Detach</button
          >
        {/if}
      </p>
    {/if}
    {#if handoffOpen}
      <HandoffPicker
        agents={store.agentsFor(workspaceKey)}
        preselect={store.recipientPlan(rowKey).recipient?.id ?? ""}
        {now}
        onConfirm={handOff}
        onCancel={() => (store.handoffAsk = "")}
      />
    {/if}
    {#if open && paths.length}
      <div class="decision-paths" data-ask-alternatives>
        <span class="ask-links-label">Other paths</span>
        <ul>
          {#each paths as p, i (i)}
            <li>
              <b>{p.action}</b>{#if p.consequence}<span class="sep">—</span
                >{p.consequence}{/if}
            </li>
          {/each}
        </ul>
      </div>
    {/if}
    {#if open && entry.if_no_answer}
      <p class="decision-standing">
        <Icon name="book" /><span>If no one answers: {entry.if_no_answer}</span>
      </p>
    {/if}
    {#if banner}<DecisionBanner {banner} />{/if}
  </section>
{/if}
