<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import {
    initials,
    stampTime,
    stripSubjectEcho,
  } from "$lib/inboxThreadModel.js";

  /**
   * One message: author line, prose (markdown, sanitized, tables included),
   * review and evidence links. `byline` is false when a proposal continues
   * the same turn and shares this message's author line.
   *
   * @type {{
   *   entry: any,
   *   now: number,
   *   note?: boolean,
   *   what?: string,
   *   me?: { name: string, initials: string },
   *   organizationSlug?: string,
   *   workspaceSlug?: string,
   *   pending?: any,
   *   onEdit?: () => void,
   *   onRetry?: () => void,
   *   showHost?: boolean,
   *   subject?: string,
   *   peers?: Map<string, string> | null,
   * }}
   */
  let {
    entry,
    now,
    /** A human note: kept on the thread, never sent as a reply. */
    note = false,
    what = "",
    me = { name: "You", initials: "Y" },
    organizationSlug = "",
    workspaceSlug = "",
    pending = null,
    onEdit,
    onRetry,
    showHost = true,
    subject = "",
    /** Host labels from `compactHostLabels`, so bylines stay distinct. */
    peers = null,
  } = $props();

  const human = $derived(entry.actor?.kind === "human");
  const who = $derived(parseAgentIdentity(entry.actor ?? {}));
  const name = $derived(human ? "You" : who.name);
  // `subject` is set only on a thread's first message: its opening line
  // often repeats the title verbatim.
  const body = $derived(stripSubjectEcho(entry.body ?? "", subject));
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
  class={[
    "message",
    {
      "is-pending": pending,
      "is-note": note,
    },
  ]}
  data-note={note ? "" : undefined}
  data-component="MessageItem"
>
  <div class="byline">
    {#if human}
      <span class="avatar is-me" aria-hidden="true">{me.initials}</span>
      <span class="byline-who">You</span>
    {:else}
      <span class="avatar" aria-hidden="true">{initials(name).slice(0, 1)}</span
      >
      <span class="byline-who" translate="no" title={who.full}>{name}</span>
      {#if showHost && who.host}<span class="byline-host"
          ><HostTag host={who.host} display={who.hostLabel} {peers} /></span
        >{/if}
    {/if}
    {#if note}<span class="message-note-tag" title="Notes don’t wake the agent"
        ><Icon name="comment" />Note</span
      >{/if}
    {#if what}<span class="byline-what">{what}</span>{/if}
    <time datetime={entry.created_at}
      >{pending ? "" : stampTime(entry.created_at, now)}</time
    >
  </div>
  <div class="prose">
    <MarkdownRenderer source={body} {organizationSlug} {workspaceSlug} />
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
      class={["message-state", { "is-failed": pending.state === "failed" }]}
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
        <!-- An uncertain send may have landed: editing would re-post it. -->
        {#if onEdit && !pending.uncertain}<button
            class="text-btn"
            type="button"
            onclick={onEdit}>Edit</button
          >{/if}
      {/if}
    </div>
  {/if}
</article>
