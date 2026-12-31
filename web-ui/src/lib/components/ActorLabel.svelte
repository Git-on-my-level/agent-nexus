<script>
  import { fromAction } from "svelte/attachments";
  import ActorAvatar from "$lib/components/ActorAvatar.svelte";
  import { isRawAgentId } from "$lib/agentIdentity.js";
  import { truncateActorDisplayName } from "$lib/avatarModel.js";
  import Time from "$lib/time/Time.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";

  /**
   * An actor on a row: avatar plus name.
   *
   * Pass `cell` (from `buildOwnerDisplay`) for a dense owner column. That
   * mode keeps the accessible name, the pending placeholder, and the
   * `data-owner-*` hooks the work table tests read. A raw machine id never
   * leads: it reads "Agent", with the id in the title. An agent is marked
   * for assistive tech only.
   *
   * Without `cell`, this is the timestamped byline used on messages.
   */

  /** @type {{
   *   cell?: null | { pending?: boolean, name?: string, isAgent?: boolean, title?: string, seed?: string },
   *   label?: string,
   *   seed?: string,
   *   size?: 'xs'|'sm'|'md'|'lg',
   *   timestamp?: string,
   *   prefix?: string,
   *   truncate?: boolean,
   *   nameClass?: string,
   *   class?: string,
   *   avatarClass?: string,
   * }} */
  let {
    cell = undefined,
    label = "",
    seed = "",
    size = undefined,
    timestamp = "",
    prefix = "",
    truncate = true,
    nameClass = "text-meta font-semibold leading-tight text-fg",
    class: extraClass = "",
    avatarClass = "",
  } = $props();

  let ownerMode = $derived(cell !== undefined);
  let ownerName = $derived(
    cell && isRawAgentId(cell.name) ? "Agent" : (cell?.name ?? ""),
  );
  let ownerTitle = $derived(
    cell
      ? [
          cell.title,
          ownerName !== cell.name && cell.title !== cell.name ? cell.name : "",
        ]
          .filter(Boolean)
          .join(" · ")
      : "",
  );
  let actorSize = $derived(size ?? (ownerMode ? "xs" : "sm"));
  let displayLine = $derived(
    truncate
      ? truncateActorDisplayName(label)
      : String(label ?? "").trim() || "—",
  );
</script>

{#if ownerMode}
  {#if !cell}
    <span class="text-fg-subtle">—</span>
  {:else if cell.pending}
    <span
      class="inline-flex min-w-0 items-center gap-2 {extraClass}"
      title={cell.title}
      data-owner-pending
    >
      <span class="owner-skeleton owner-skeleton--avatar" aria-hidden="true"
      ></span>
      <span class="owner-skeleton owner-skeleton--name" aria-hidden="true"
      ></span>
      <span class="sr-only">Loading owner</span>
    </span>
  {:else}
    <span
      class="inline-flex min-w-0 items-center gap-1.5 {extraClass}"
      title={ownerTitle}
      data-owner-name={ownerName}
      data-owner-agent={cell.isAgent ? "" : undefined}
    >
      <ActorAvatar label={ownerName} seed={cell.seed} size={actorSize} />
      <span class="min-w-0 truncate text-meta text-fg">{ownerName}</span>
      {#if cell.isAgent}<span class="sr-only">(agent)</span>{/if}
    </span>
  {/if}
{:else}
  <span class="inline-flex min-w-0 items-center gap-2 {extraClass}">
    <ActorAvatar {label} {seed} size={actorSize} class={avatarClass} />
    <span class="flex min-w-0 items-center gap-1">
      {#if prefix}
        <span class="shrink-0 text-micro text-fg-muted">{prefix}</span>
      {/if}
      <!-- A name shortened in script always gets its tip; one cut only by
           the ellipsis gets it while it is cut. -->
      <span
        class="min-w-0 truncate {nameClass}"
        {@attach fromAction(tooltip, () => ({
          text: label,
          ifClipped: displayLine === label,
        }))}
        >{displayLine}</span
      >
      {#if timestamp}
        <Time
          value={timestamp}
          fallback="—"
          class="shrink-0 text-micro leading-tight text-fg-muted"
        />
      {/if}
    </span>
  </span>
{/if}

<style>
  .owner-skeleton {
    display: inline-block;
    border-radius: var(--radius-sm);
    background: var(--line-subtle);
  }
  .owner-skeleton--avatar {
    height: 1.25rem;
    width: 1.25rem;
    flex-shrink: 0;
  }
  .owner-skeleton--name {
    height: 0.5rem;
    width: 3.5rem;
  }
  @media (prefers-reduced-motion: no-preference) {
    .owner-skeleton {
      animation: owner-skeleton-pulse 1.4s ease-in-out infinite;
    }
  }
  @keyframes owner-skeleton-pulse {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.45;
    }
  }
</style>
