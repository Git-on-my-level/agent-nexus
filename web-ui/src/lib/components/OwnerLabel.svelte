<script>
  import ActorAvatar from "$lib/components/ActorAvatar.svelte";
  import { isRawAgentId } from "$lib/agentIdentity.js";

  /**
   * One owner in a dense list: an avatar and a short name, with the role /
   * host / handle in the title. An agent is marked for assistive tech only:
   * a glyph beside every agent's name read as noise. A raw machine id never
   * leads: it reads "Agent", with the id one hover away.
   *
   * The cell comes from `buildOwnerDisplay` so the page resolves ids once for
   * the whole list. A pending cell is a placeholder of the same height and
   * position as the name that replaces it — the row never moves.
   */

  /** @type {{
   *   cell?: null | { pending: boolean, name: string, isAgent: boolean, title: string, seed: string },
   *   size?: 'xs'|'sm'|'md',
   *   class?: string,
   * }} */
  let { cell = null, size = "xs", class: extraClass = "" } = $props();

  let name = $derived(
    cell && isRawAgentId(cell.name) ? "Agent" : (cell?.name ?? ""),
  );
  let title = $derived(
    cell
      ? [
          cell.title,
          name !== cell.name && cell.title !== cell.name ? cell.name : "",
        ]
          .filter(Boolean)
          .join(" · ")
      : "",
  );
</script>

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
    <span class="owner-skeleton owner-skeleton--name" aria-hidden="true"></span>
    <span class="sr-only">Loading owner</span>
  </span>
{:else}
  <span
    class="inline-flex min-w-0 items-center gap-1.5 {extraClass}"
    {title}
    data-owner-name={name}
    data-owner-agent={cell.isAgent ? "" : undefined}
  >
    <ActorAvatar label={name} seed={cell.seed} {size} />
    <span class="min-w-0 truncate text-meta text-fg">{name}</span>
    {#if cell.isAgent}<span class="sr-only">(agent)</span>{/if}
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
