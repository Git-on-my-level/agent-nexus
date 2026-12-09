<script>
  import Section from "$lib/components/page/Section.svelte";
  import ActorLabel from "$lib/components/ActorLabel.svelte";
  import AnxRefChip from "$lib/components/AnxRefChip.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import ProvenanceChip from "$lib/components/ProvenanceChip.svelte";
  import {
    actorDisplayLabel,
    actorRegistry,
    agentRegistry,
    isKnownActor,
    principalRegistry,
  } from "$lib/actorSession";
  import { nextActionOvertaken, planNextSteps } from "$lib/planNext.js";
  import { authoredProvenance } from "$lib/reportProvenance.js";

  /**
   * Who is next on an initiative: who acts, the plan steps that are ready,
   * a hand-written note the plan has not passed, blockers and the wake
   * condition. Renders nothing when there is none of that.
   *
   * @type {{ work: any, plan: any, planState: any, summary: any, chips: Record<string, any> }}
   */
  let { work, plan, planState, summary, chips } = $props();
  let effectivePlanState = $derived(planState);
  let cardSummary = $derived(summary);

  /**
   * What happens next, from the plan rather than from an annotation.
   *
   * Core recomputes `next_steps` on every plan read — the steps whose
   * dependencies are all done and which are neither done nor blocked — and
   * `planNextSteps` only names and orders the ids it sent, with core's own
   * `next` first so this page and the Tasks row cannot pick different ones.
   * The page used to print `next_action`, a field somebody typed once: on a
   * card whose first phase had since finished, that was the page's most
   * confident wrong sentence.
   */
  let nextSteps = $derived(
    planNextSteps(plan, effectivePlanState, {
      preferred: cardSummary?.next?.id ?? "",
    }),
  );
  /** How many ready steps fit before the rest become a count. */
  const NEXT_PREVIEW = 3;
  let shownNextSteps = $derived(nextSteps.slice(0, NEXT_PREVIEW));
  /** Computed step status by id, for the one word the header needs. */
  let stepStatus = $derived(
    new Map(
      (Array.isArray(effectivePlanState?.steps)
        ? effectivePlanState.steps
        : []
      ).map((step) => [String(step?.id ?? ""), String(step?.status ?? "")]),
    ),
  );
  /**
   * Who acts next.
   *
   * `next_actor` is a free-text annotation, so it holds an actor on a card an
   * agent filed properly and the word "agent" on one where somebody wrote
   * down a role — which the avatar then rendered as "AG agent", initials for
   * nobody. So it is used when a registry can actually name it, and the card's
   * owner answers otherwise. A role nobody can name is still shown, as the
   * word it is: it says a person is not holding this, which is a fact worth
   * having. Nothing here invents a name.
   */
  let nextActor = $derived.by(() => {
    for (const candidate of [
      work?.next_actor,
      work?.owner,
      cardSummary?.owner,
    ]) {
      const value = String(candidate ?? "").trim();
      if (
        value &&
        isKnownActor(value, $actorRegistry, $principalRegistry, $agentRegistry)
      ) {
        return {
          id: value,
          label: actorDisplayLabel(value, $actorRegistry, $principalRegistry),
          named: true,
        };
      }
    }
    const role = String(work?.next_actor ?? "").trim();
    if (!role) return null;
    /*
     * Still through `actorDisplayLabel`: it is what turns a synthetic handle
     * — `agent_ext_0123…`, which is a machine identifier and not a name — into
     * "Workspace member". A role somebody typed comes back as the word they
     * typed, which is the honest answer for it.
     */
    return {
      id: "",
      label: actorDisplayLabel(role, $actorRegistry, $principalRegistry),
      named: false,
    };
  });
  /**
   * How the card stands with whoever acts next.
   *
   * The verb follows the lead step's computed status: a step somebody is
   * already working is not one anybody is waiting on. The status line and the
   * Next section both use it, so the page says one thing in two places.
   */
  let waitingVerb = $derived(
    shownNextSteps.length && stepStatus.get(shownNextSteps[0].id) === "active"
      ? "with"
      : "waiting on",
  );
  /**
   * The hand-written next action, where the plan has not already passed it.
   *
   * A note that names a finished step and no open one has been overtaken, and
   * showing it beside a computed next step would be the page contradicting
   * itself. There is no honest age to date it with either — `updated_at` is
   * the card's concurrency token, which a phase move bumps — so a note that
   * still stands is marked as hand-written rather than stamped with a time
   * nobody wrote it at.
   */
  let nextNote = $derived.by(() => {
    const note = String(work?.next_action ?? "").trim();
    if (!note) return "";
    return nextActionOvertaken(note, plan, effectivePlanState) ? "" : note;
  });

  let hasNext = $derived(
    Boolean(
      nextSteps.length ||
      nextActor ||
      nextNote ||
      work?.blockers?.length ||
      work?.wake_condition,
    ),
  );
</script>

{#if hasNext}
  <Section label="Who is next" data-initiative-next>
    <!--
    Who acts next, as a name a reader recognises. A `next_actor` no
    registry can name is a role, not a principal, so it is written
    as the word it is rather than given initials and an avatar.
  -->
    <p class="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
      {#if nextActor?.named}<ActorLabel
          label={nextActor.label}
          seed={nextActor.id}
          size="xs"
          prefix={nextSteps.length ? waitingVerb : "owner"}
        />{:else if nextActor}<span
          class="min-w-0 break-words text-primary [overflow-wrap:anywhere]"
          data-next-actor-role
          >Next actor: {nextActor.label} — no principal named</span
        >{:else}<span class="text-secondary">Nobody assigned</span>{/if}
    </p>
    {#if shownNextSteps.length}
      <!-- The steps core computed as ready: their dependencies are
         done and nothing about them is blocked, named by the plan's
         own titles. -->
      <ul
        class="mt-2 space-y-1 break-words text-sm text-primary"
        data-next-steps
      >
        {#each shownNextSteps as step (step.id)}
          <li
            class="flex flex-wrap items-center gap-x-2 gap-y-1"
            data-next-step={step.id}
          >
            <span
              class="inline-block h-1.5 w-1.5 shrink-0 rounded-full {stepStatus.get(
                step.id,
              ) === 'active'
                ? 'bg-accent-solid'
                : 'bg-tertiary'}"
              aria-hidden="true"
            ></span>
            <span class="min-w-0">{step.title}</span>
            {#if stepStatus.get(step.id) === "active"}<span
                class="text-xs text-secondary">in progress</span
              >{/if}
            {#if step.ref}
              <AnxRefChip refValue={step.ref} showKind={false} {...chips} />
            {/if}
          </li>
        {/each}
        {#if nextSteps.length > shownNextSteps.length}
          <li class="text-xs text-secondary" data-next-more>
            +{nextSteps.length - shownNextSteps.length} more ready
          </li>
        {/if}
      </ul>
    {/if}
    {#if nextNote}
      <div
        class="mt-2 flex flex-wrap items-baseline gap-x-2 gap-y-1"
        data-next-note
      >
        <MarkdownRenderer
          inline
          source={nextNote}
          class="min-w-0 break-words text-sm text-secondary"
          {...chips}
        />
        <!-- Hand-written, beside steps that are computed. No date: a
           card's `updated_at` is its concurrency token, so stamping
           this note with it would claim a rewrite nobody made. -->
        <ProvenanceChip model={authoredProvenance({ reviewable: false })} />
      </div>
    {/if}
    {#if work.blockers?.length}
      <ul
        class="mt-2 list-disc space-y-1 break-words pl-5 text-sm text-warn-text"
      >
        {#each work.blockers as blocker}<li>
            <MarkdownRenderer inline source={blocker} {...chips} />
          </li>{/each}
      </ul>
    {/if}
    {#if work.wake_condition}<p class="mt-2 text-xs text-secondary">
        Wakes when: {work.wake_condition}
      </p>{/if}
  </Section>
{/if}
