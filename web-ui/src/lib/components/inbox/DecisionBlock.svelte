<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import {
    deadlineCue,
    echoesSubject,
    initials,
    isOpenProposal,
    proposalOptions,
    proposalVerb,
    stakesItems,
    stampTime,
  } from "$lib/inboxThreadModel.js";
  import DecisionBanner from "./DecisionBanner.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * One proposal: title, situation and impact, review links, stakes, and the
   * options as a radiogroup. The recommended option is tinted; a pick seals
   * with a spring check and the others recede. A superseded proposal folds
   * to one quiet struck-through line that expands on demand.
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
  } = $props();

  const who = $derived(parseAgentIdentity(entry.actor ?? {}));

  const { store, actions } = inboxContext();

  const superseded = $derived(Boolean(entry.superseded_by));
  const options = $derived(proposalOptions(entry));
  const held = $derived(store.picks[entry.id]);
  const open = $derived(isOpenProposal(entry) && held === undefined);
  const chosenIndex = $derived(
    held !== undefined
      ? held
      : decision
        ? options.findIndex((o) => o.label === decision.chosen_text)
        : -1,
  );
  const sealing = $derived(store.justPicked === entry.id);
  const stakes = $derived(open ? stakesItems(entry.stakes) : []);
  const due = $derived(open ? deadlineCue(entry.decide_by, now) : null);
  const banner = $derived(
    store.banner?.key === rowKey && store.banner?.proposalId === entry.id
      ? store.banner
      : null,
  );
  const prose = $derived(
    [entry.situation, entry.impact, entry.details].filter(Boolean).join("\n\n"),
  );
  const links = $derived(
    (entry.review_links ?? [])
      .map((l) =>
        typeof l === "string"
          ? { label: l, href: /^https?:/.test(l) ? l : "" }
          : {
              label: String(l?.label || l?.title || l?.url || ""),
              href: String(l?.url || ""),
            },
      )
      .filter((l) => l.label),
  );
  let expanded = $state(false);
  let ownOptions = $state(null);
  // Only the open proposal drives the jump chip and number-key guard.
  $effect(() => {
    if (open && ownOptions) optionsEl = ownOptions;
  });

  function choose(index) {
    if (!open) return;
    void actions.pick(
      rowKey,
      entry,
      index,
      options[index],
      store.drafts[rowKey] ?? "",
    );
  }
</script>

{#snippet byline(verb)}
  <div class="byline">
    <span class="avatar" aria-hidden="true"
      >{initials(who.name).slice(0, 1)}</span
    >
    <span class="byline-who" translate="no" title={who.full}>{who.name}</span>
    {#if showHost && who.host}<span class="byline-host"
        ><HostTag host={who.host} display={who.hostLabel} /></span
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
      {#if prose}<div class="prose">
          <MarkdownRenderer source={prose} {organizationSlug} {workspaceSlug} />
        </div>{/if}
    {/if}
  </section>
{:else}
  <section
    class="decision {open ? 'is-open' : 'is-decided'}"
    class:is-continued={continued}
    id="decision-{entry.id}"
    data-component="DecisionBlock"
    aria-label="Proposal"
  >
    {#if !continued}{@render byline(proposalVerb(entry))}{/if}
    {#if !echoesSubject(entry.title, subject)}
      <h3 class="decision-title">{entry.title}</h3>
    {/if}
    {#if prose}
      <div class="prose">
        <MarkdownRenderer source={prose} {organizationSlug} {workspaceSlug} />
      </div>
    {/if}
    {#if open && links.length}
      <div class="refs">
        {#each links as l, i (i)}
          {#if l.href}
            <a
              class="ref"
              href={l.href}
              target="_blank"
              rel="noopener noreferrer"
              ><Icon name="link" /><span>{l.label}</span></a
            >
          {:else}
            <span class="ref"><Icon name="link" /><span>{l.label}</span></span>
          {/if}
        {/each}
      </div>
    {/if}
    {#if stakes.length || due}
      <div class="decision-meta">
        {#if stakes.length}
          <span>
            <Icon name="shield" />
            <span>
              {#each stakes as s, i (i)}{#if i}<span class="sep">·</span
                  >{/if}<span class="tone-{s.tone}">{s.text}</span>{/each}
            </span>
          </span>
        {/if}
        {#if due}
          <span class="decision-due" class:tone-danger={due.tone === "danger"}
            ><Icon name="clock" />Decide {due.text}</span
          >
        {/if}
      </div>
    {/if}
    {#if options.length}
      <div
        class="decision-options"
        role="radiogroup"
        aria-label="Options"
        bind:this={ownOptions}
      >
        {#each options as o, i (i)}
          {@const chosen = chosenIndex === i}
          {@const decided = !open}
          <button
            class="decision-option"
            class:is-recommended={o.recommended && !decided}
            class:is-chosen={chosen}
            class:is-sealing={chosen && sealing}
            class:is-dim={decided && !chosen}
            class:is-dimming={decided && !chosen && sealing}
            type="button"
            role="radio"
            aria-checked={chosen}
            disabled={decided}
            title={decided ? undefined : `Press ${i + 1} to choose`}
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
                  >{/if}</span
              >
              {#if o.detail}<span class="option-detail">{o.detail}</span>{/if}
            </span>
          </button>
        {/each}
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
