<script>
  /**
   * Watch with nothing pinned: a short list of what can be. The workspace's
   * dashboards come first, its default marked, then the built-in Loops and
   * Trends views. One click pins a row, and the first pin becomes where
   * Watch lands.
   *
   * @type {{
   *   reports: Array<{ id: string, ref: string, title?: string }>,
   *   loaded: boolean,
   *   failed?: boolean,
   *   suggestedRefs?: string[],
   *   hasMore?: boolean,
   *   loading?: boolean,
   *   onload?: () => void,
   *   onretry?: () => void,
   *   onpin: (ref: string) => void,
   *   onpinview: (key: string) => void,
   *   href: (report: object) => string,
   *   viewHref: (key: string) => string,
   * }}
   */
  import { BUILTIN_VIEWS } from "$lib/watchLayout.js";

  let {
    reports,
    loaded,
    failed = false,
    suggestedRefs = [],
    hasMore = false,
    loading = false,
    onload,
    onretry,
    onpin,
    onpinview,
    href,
    viewHref,
  } = $props();

  // The workspace default first: it is the one somebody chose for everyone.
  let ordered = $derived([
    ...reports.filter((report) => suggestedRefs.includes(report.ref)),
    ...reports.filter((report) => !suggestedRefs.includes(report.ref)),
  ]);
</script>

<section
  class="starter"
  aria-labelledby="watch-starter-title"
  data-watch-starter
>
  <h2 id="watch-starter-title" class="text-body font-semibold text-fg">
    Pin what you want to watch
  </h2>
  <p class="mt-1 text-meta text-fg-muted">
    Each pin is a tab here; the first one is where Watch opens.
  </p>

  <h3 class="pg-section-label mt-4">Dashboards</h3>
  {#if failed && !reports.length}
    <p class="row text-meta text-fg-muted">
      Couldn't load dashboards.
      <button type="button" class="ui-prose-link" onclick={onretry}
        >Retry</button
      >
    </p>
  {:else if !loaded}
    <p class="row text-meta text-fg-muted" role="status">Loading dashboards…</p>
  {:else if !ordered.length}
    <p class="row text-meta text-fg-muted" data-watch-starter-no-reports>
      No dashboards yet. An agent publishes one as a visual-report document.
    </p>
  {:else}
    <ul class="divide-y divide-line-subtle">
      {#each ordered as report (report.id)}
        <li class="row" data-watch-starter-report={report.ref}>
          <a class="name hover:underline" href={href(report)}
            >{report.title || "Dashboard"}</a
          >
          {#if suggestedRefs.includes(report.ref)}
            <span class="text-micro text-fg-muted">Workspace default</span>
          {/if}
          <button
            type="button"
            class="ui-btn-secondary pin"
            onclick={() => onpin(report.ref)}
            aria-label={`Pin ${report.title || "dashboard"}`}>Pin</button
          >
        </li>
      {/each}
      {#if hasMore}
        <li class="row">
          <button
            type="button"
            class="ui-prose-link text-meta"
            disabled={loading}
            onclick={onload}
            >{loading ? "Loading…" : "Load more dashboards"}</button
          >
        </li>
      {/if}
    </ul>
  {/if}

  <h3 class="pg-section-label mt-4">Built-in views</h3>
  <ul class="divide-y divide-line-subtle">
    {#each BUILTIN_VIEWS as view (view.key)}
      <li class="row" data-watch-starter-view={view.key}>
        <a class="name hover:underline" href={viewHref(view.key)}
          >{view.label}</a
        >
        <span class="min-w-0 flex-1 text-micro text-fg-muted">{view.text}</span>
        <button
          type="button"
          class="ui-btn-secondary pin"
          onclick={() => onpinview(view.key)}
          aria-label={`Pin ${view.label}`}>Pin</button
        >
      </li>
    {/each}
  </ul>
</section>

<style>
  .starter {
    max-width: 40rem;
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-8);
    min-height: 2.75rem;
    padding: var(--space-4) 0;
  }
  .name {
    min-width: 0;
    color: var(--text-primary);
    font-size: var(--text-sm);
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .row > .name:first-child {
    flex: 0 1 auto;
  }
  .pin {
    margin-left: auto;
    flex: none;
    min-height: 1.75rem;
    padding: 0 0.75rem;
    font-size: var(--text-sm);
  }
</style>
