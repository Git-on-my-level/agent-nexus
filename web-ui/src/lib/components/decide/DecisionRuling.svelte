<script>
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import InfoTip from "$lib/components/InfoTip.svelte";
  import RefChip from "$lib/components/RefChip.svelte";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession.js";
  import { safeSourceHref } from "$lib/work/presentation.js";
  import RulingMatcherSummary from "./RulingMatcherSummary.svelte";
  import {
    mutationConfirmations,
    mutationOutbox,
  } from "$lib/mutationOutbox.js";
  import {
    confirmRulingTarget,
    enqueueRulingConfirm,
    enqueueRulingRevoke,
    revokeTarget,
  } from "$lib/standingRulings.js";
  import { askPolicy, loadAskPolicy } from "$lib/askPolicyWork.js";
  import { readerScope } from "$lib/readerScope.js";
  import { actsForYou, isShadow, liveAllowed } from "$lib/rulingMatcher.js";

  let { ruling, href, workspaceHref, crossWorkspace = false } = $props();
  let sending = $state(false);
  let saveError = $state("");
  let confirmTarget = $derived(confirmRulingTarget(ruling.ruling_id));
  let dismissTarget = $derived(revokeTarget(ruling.ruling_id));
  let target = $derived(
    $mutationOutbox.find((row) =>
      [confirmTarget, dismissTarget].includes(row.target),
    )?.target ||
      [confirmTarget, dismissTarget].find((key) => $mutationConfirmations[key]),
  );
  let status = $derived(String(ruling?.status ?? "").trim());
  let open = $derived(!status || status === "proposed");
  let canDecide = $derived(isHumanWorkspacePrincipal($authenticatedAgent));
  let sourceRef = $derived(/^event:.+/.test(ruling.source ?? ""));
  let sourceUrl = $derived(safeSourceHref(ruling.source));
  let matcher = $derived(
    ruling?.matcher && Array.isArray(ruling.matcher.predicates)
      ? ruling.matcher
      : null,
  );
  let live = $derived(
    liveAllowed(
      matcher,
      $askPolicy.scope === $readerScope ? $askPolicy.data?.active?.rules : null,
    ),
  );
  let statusCopy = $derived(
    status === "active"
      ? matcher && isShadow(matcher)
        ? "This ruling is in shadow."
        : "This ruling is in effect."
      : status === "revoked"
        ? "This ruling has been revoked."
        : status === "superseded"
          ? "This ruling was superseded."
          : status === "withdrawn"
            ? "This proposal was withdrawn."
            : "This ruling’s status is unavailable.",
  );

  $effect(() => {
    if (open && matcher && canDecide && !crossWorkspace) void loadAskPolicy();
  });

  async function submit(confirm, mode = "") {
    if (!canDecide || sending || target) return;
    sending = true;
    saveError = "";
    try {
      const options = {
        id: ruling.ruling_id,
        question: ruling.question,
        contentDigest: ruling.content_digest,
        href,
        mode,
      };
      await (confirm
        ? enqueueRulingConfirm(options)
        : enqueueRulingRevoke(options));
    } catch {
      saveError = "Couldn’t save this choice on this device. It was not sent.";
    } finally {
      sending = false;
    }
  }
</script>

<div class="space-y-2 text-meta">
  <p class="text-fg-muted">
    <span class="font-mono">{ruling.ruling_id}</span>
    · {ruling.scope === "account" ? "Account" : "Workspace"} · {ruling.topic}
  </p>
  {#if matcher}
    <RulingMatcherSummary
      {matcher}
      preview={ruling.preview}
      previewOpen
      showMode={false}
    />
    {#if actsForYou(matcher)}
      <p
        class="flex items-center gap-1.5 text-micro text-warn-text"
        data-ruling-acts-for-you
      >
        Acts for you once it is live
        <InfoTip
          label="Why only you can confirm this"
          text="This effect changes what reaches Decide. A person must confirm the ruling directly."
        />
      </p>
    {/if}
  {/if}
  {#if ruling.source_quote}
    <blockquote
      class="whitespace-pre-wrap border-l border-line pl-3 [overflow-wrap:anywhere]"
    >
      {ruling.source_quote}
    </blockquote>
  {/if}
  {#if sourceRef}
    <RefChip
      href={workspaceHref(`/r/${encodeURIComponent(ruling.source)}`)}
      title={ruling.source}>Source event</RefChip
    >
  {:else if sourceUrl}
    <a class="ui-prose-link" href={sourceUrl}>Source evidence</a>
  {:else if ruling.source}
    <p class="break-all text-fg-muted">{ruling.source}</p>
  {/if}
  {#if ruling.status_hint}
    <p class="text-fg-muted">
      Imported status {ruling.status_hint}
      {#if ruling.superseded_by_hint}· superseded by {ruling.superseded_by_hint}{/if}
    </p>
  {/if}
  {#if ruling.relations?.length}
    <ul class="text-fg-muted">
      {#each ruling.relations as relation (relation.ruling_id)}
        <li class="capitalize">
          {relation.kind} <span class="font-mono">{relation.ruling_id}</span>
        </li>
      {/each}
    </ul>
  {/if}
  {#if !open}
    <p class="text-fg-muted" data-ruling-closed={status}>{statusCopy}</p>
  {/if}
  {#if target && (!$mutationConfirmations[target] || open)}
    <MutationSendStatus {target} />
  {:else if open && crossWorkspace}
    <a class="ui-btn-secondary" {href}>Open in Decide</a>
  {:else if open && canDecide}
    <div class="flex flex-wrap gap-2">
      <button
        type="button"
        class="ui-btn-primary max-lg:min-h-11"
        disabled={sending || (matcher && !live.ok)}
        onclick={() => submit(true, matcher ? "live" : "")}
      >
        {matcher ? "Confirm" : "Confirm ruling"}
      </button>
      {#if matcher}
        <button
          type="button"
          class="ui-btn-secondary max-lg:min-h-11"
          disabled={sending}
          onclick={() => submit(true, "shadow")}>Confirm as shadow only</button
        >
      {/if}
      <button
        type="button"
        class="ui-btn-secondary max-lg:min-h-11"
        disabled={sending}
        onclick={() => submit(false)}
      >
        {matcher ? "Reject" : "Dismiss proposal"}
      </button>
    </div>
    {#if matcher}
      <p class="text-micro text-fg-muted" data-ruling-shadow-help>
        {#if !live.ok}{live.reason}
        {/if}
        Shadow records matches without applying the ruling.
      </p>
    {/if}
  {/if}
  {#if saveError}
    <p role="alert">{saveError}</p>
  {/if}
</div>
