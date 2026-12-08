<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import { agentName, initials, stampTime } from "$lib/inboxThreadModel.js";

  /**
   * One message: author line, prose (markdown, sanitized, tables included),
   * review and evidence links. `byline` is false when a proposal continues
   * the same turn and shares this message's author line.
   *
   * @type {{
   *   entry: any,
   *   now: number,
   *   what?: string,
   *   me?: { name: string, initials: string },
   *   organizationSlug?: string,
   *   workspaceSlug?: string,
   *   pending?: any,
   *   onEdit?: () => void,
   *   onRetry?: () => void,
   * }}
   */
  let {
    entry,
    now,
    what = "",
    me = { name: "You", initials: "Y" },
    organizationSlug = "",
    workspaceSlug = "",
    pending = null,
    onEdit,
    onRetry,
  } = $props();

  const human = $derived(entry.actor?.kind === "human");
  const name = $derived(human ? "You" : agentName(entry.actor));
  const refs = $derived(
    [...(entry.links ?? []), ...(entry.evidence ?? [])]
      .map((l) =>
        typeof l === "string"
          ? { label: l, href: /^https?:/.test(l) ? l : "", note: "" }
          : {
              label: String(l?.label || l?.title || l?.ref || l?.url || ""),
              href: String(l?.url || l?.href || ""),
              note: String(l?.note || l?.detail || ""),
            },
      )
      .filter((l) => l.label),
  );
</script>

<article
  class="message"
  class:is-pending={pending}
  data-component="MessageItem"
>
  <div class="byline">
    {#if human}
      <span class="avatar is-me" aria-hidden="true">{me.initials}</span>
      <span class="byline-who">You</span>
    {:else}
      <span class="avatar" aria-hidden="true">{initials(name).slice(0, 1)}</span
      >
      <span class="byline-who" translate="no">{name}</span>
      {#if entry.actor?.host}<span class="byline-host" translate="no"
          >{entry.actor.host}</span
        >{/if}
    {/if}
    {#if what}<span class="byline-what">{what}</span>{/if}
    <time datetime={entry.created_at}
      >{pending ? "" : stampTime(entry.created_at, now)}</time
    >
  </div>
  <div class="prose">
    <MarkdownRenderer
      source={entry.body ?? ""}
      {organizationSlug}
      {workspaceSlug}
    />
  </div>
  {#if refs.length}
    <div class="refs">
      {#each refs as ref, i (i)}
        {#if ref.href}
          <a
            class="ref"
            href={ref.href}
            target="_blank"
            rel="noopener noreferrer"
          >
            <Icon name="link" /><span>{ref.label}</span>{#if ref.note}<em
                >{ref.note}</em
              >{/if}
          </a>
        {:else}
          <span class="ref"
            ><Icon name="link" /><span>{ref.label}</span>{#if ref.note}<em
                >{ref.note}</em
              >{/if}</span
          >
        {/if}
      {/each}
    </div>
  {/if}
  {#if pending}
    <div
      class="message-state"
      class:is-failed={pending.state === "failed"}
      role="status"
    >
      {#if pending.state === "holding"}Sending in a moment…
      {:else if pending.state === "sending"}Sending…
      {:else}
        <span>{pending.error}</span>
        {#if onRetry}<button
            class="text-btn"
            type="button"
            title={pending.expired
              ? "Confirmation window expired; sending again uses a new key and may duplicate."
              : undefined}
            onclick={onRetry}
            >{pending.expired ? "Retry as new" : "Retry"}</button
          >{/if}
        {#if onEdit}<button class="text-btn" type="button" onclick={onEdit}
            >Edit</button
          >{/if}
      {/if}
    </div>
  {/if}
</article>
