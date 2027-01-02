<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { dashboardLinks } from "$lib/askVisuals.js";
  import { blockList, refChips, reviewLinks } from "$lib/inboxDecisionModel.js";

  /**
   * Where the ask points: the work it blocks, typed workspace refs (cards,
   * docs, events, rulings) as chips, dashboards, and external review links. Each typed
   * ref links through the workspace's ref route when one is given.
   *
   * @type {{ entry: any, refHref?: ((ref: string) => string) | null, skip?: string[], dashboardHref?: ((link: object) => string) | null, workspace?: string }}
   */
  let {
    entry,
    refHref = null,
    skip = [],
    dashboardHref = null,
    workspace = "",
  } = $props();

  const blocks = $derived(blockList(entry));
  const titles = $derived(
    new Map(blocks.items.filter((b) => b.title).map((b) => [b.ref, b.title])),
  );
  const chips = $derived(
    refChips(entry, {
      skip: [...skip, ...blocks.items.map((b) => b.ref)],
      titles,
    }),
  );
  const dashboards = $derived(
    dashboardLinks(entry, { workspace, resolve: dashboardHref }),
  );
  const external = $derived(reviewLinks(entry));
  const href = (ref) => (refHref ? refHref(ref) : "");
</script>

{#if blocks.items.length || blocks.more}
  <div class="ask-links" data-ask-blocks>
    <span class="ask-links-label">Blocks</span>
    {#each blocks.items as b (b.ref)}
      {#if href(b.ref)}
        <a class="ref-chip is-block" href={href(b.ref)} title={b.ref}
          ><Icon name="layers" /><span>{b.title || b.ref}</span></a
        >
      {:else}
        <span class="ref-chip is-block" title={b.ref}
          ><Icon name="layers" /><span>{b.title || b.ref}</span></span
        >
      {/if}
    {/each}
    {#if blocks.more > 0}
      <span class="ask-links-more">+{blocks.more} you can’t see</span>
    {/if}
  </div>
{/if}
{#if chips.length}
  <div class="ask-links" data-ask-refs>
    <span class="ask-links-label">Related</span>
    {#each chips as c (c.ref)}
      {#if href(c.ref)}
        <a
          class="ref-chip"
          href={href(c.ref)}
          title={c.ref}
          data-ref-kind={c.kind}
          ><Icon name={c.icon} /><span class="ref-chip-kind">{c.label}</span
          ><span>{c.title}</span></a
        >
      {:else}
        <span class="ref-chip" title={c.ref} data-ref-kind={c.kind}
          ><Icon name={c.icon} /><span class="ref-chip-kind">{c.label}</span
          ><span>{c.title}</span></span
        >
      {/if}
    {/each}
  </div>
{/if}
{#if dashboards.length}
  <div class="ask-links" data-ask-dashboards>
    <span class="ask-links-label">Dashboards</span>
    {#each dashboards as d (d.key)}
      {#if d.attributes}
        <a class="ref-chip" {...d.attributes} title={d.title}
          ><Icon name="dashboard" /><span>{d.label}</span></a
        >
      {:else}
        <span class="ref-chip" title={d.title}
          ><Icon name="dashboard" /><span>{d.label}</span></span
        >
      {/if}
    {/each}
  </div>
{/if}
{#if external.length}
  <div class="refs" data-ask-review-links>
    {#each external as l, i (i)}
      {#if l.href}
        <a class="ref" href={l.href} target="_blank" rel="noopener noreferrer"
          ><Icon name="external" /><span>{l.label}</span></a
        >
      {:else}
        <span class="ref"><Icon name="link" /><span>{l.label}</span></span>
      {/if}
    {/each}
  </div>
{/if}
