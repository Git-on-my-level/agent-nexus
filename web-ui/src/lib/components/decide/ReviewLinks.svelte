<script>
  import Icon from "$lib/components/Icon.svelte";
  import { reviewHref } from "$lib/reviewLinks.js";
  import { appPath } from "$lib/workspacePaths.js";

  let { links = [], missing = false } = $props();

  const icons = {
    pr: "pullRequest",
    preview: "preview",
    screenshot: "image",
    card: "tasks",
    doc: "docs",
    link: "link",
  };
  const safeLinks = $derived(
    links
      .map((link) => ({ ...link, href: reviewHref(link.url) }))
      .filter((link) => link.href),
  );
</script>

{#if safeLinks.length}
  <div class="review-row" data-review-links>
    <span class="ui-label mb-0 shrink-0">Review</span>
    <ul aria-label="Review links" class="review-list">
      {#each safeLinks as link (link.url)}
        <li class="min-w-0 max-w-full">
          <a
            class="review-chip"
            href={link.href.startsWith("/") ? appPath(link.href) : link.href}
            title={link.url}
            target="_blank"
            rel="noopener noreferrer"
            data-review-kind={link.kind}
          >
            <Icon
              name={icons[link.kind] ?? icons.link}
              class="h-3.5 w-3.5 shrink-0"
            />
            <span class="truncate">{link.label}</span>
          </a>
        </li>
      {/each}
    </ul>
  </div>
{:else if missing}
  <p class="text-meta text-fg-muted" data-review-missing>
    No review link attached
  </p>
{/if}

<style>
  .review-row,
  .review-list {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.375rem;
    min-width: 0;
  }
  .review-row {
    gap: 0.375rem 0.625rem;
    padding-block: 0.125rem;
  }
  .review-chip {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    max-width: min(100%, 20rem);
    border: 1px solid var(--line);
    border-radius: 0.375rem;
    padding: 0.25rem 0.5rem;
    color: var(--accent-text);
    font-size: 0.8125rem;
    font-weight: 550;
    line-height: 1.25rem;
  }
  .review-chip:hover {
    border-color: var(--accent-text);
    background: var(--accent-soft);
  }
  .review-chip:focus-visible {
    outline: 2px solid var(--accent-text);
    outline-offset: 2px;
  }
</style>
