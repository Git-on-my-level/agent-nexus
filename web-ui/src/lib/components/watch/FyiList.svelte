<script>
  /**
   * "For your information": what agents told the reader without wanting an
   * answer. A digest that arrives every day is one row that says how many
   * times it arrived. Nothing here can be answered; a choice belongs in
   * Decide.
   */
  import { formatAgo } from "$lib/time/format.js";
  import { fyiRepeatText } from "$lib/briefOutcome.js";

  let {
    /** `brief.fyi`. */
    items = [],
    now = Date.now(),
    /** `(ref) => href` for the subject card. */
    hrefFor,
  } = $props();
</script>

{#if items.length}
  <section
    class="mt-5"
    aria-labelledby="watch-fyi-heading"
    data-source="computed:fyi"
    data-watch-fyi
  >
    <h2 id="watch-fyi-heading" class="head" data-ui-label>
      For your information · {items.length}
    </h2>
    <ul class="m-0 list-none p-0">
      {#each items as item (item.ref)}
        <li class="fyi" data-fyi-row={item.ref}>
          <p class="m-0 font-medium text-primary [overflow-wrap:anywhere]">
            {item.title}
          </p>
          {#if item.text && item.text !== item.title}
            <p
              class="m-0 mt-0.5 text-meta text-secondary [overflow-wrap:anywhere]"
            >
              {item.text}
            </p>
          {/if}
          <p class="m-0 mt-0.5 text-meta text-secondary">
            {#if item.author}<span data-author-chip>{item.author}</span><span
                aria-hidden="true"
                class="text-tertiary">{" · "}</span
              >{/if}<span>{formatAgo(item.at, now)}</span
            >{#if item.subject}<span aria-hidden="true" class="text-tertiary"
                >{" · "}</span
              ><a
                class="text-accent-text hover:underline"
                href={hrefFor?.(item.subject.ref)}
                >{item.subject.title || item.subject.ref}</a
              >{/if}{#if item.repeats > 0}<span
                aria-hidden="true"
                class="text-tertiary">{" · "}</span
              ><span data-fyi-repeats>{fyiRepeatText(item.repeats)}</span>{/if}
          </p>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  /* Section-style head (Section.svelte grammar): no slab border. */
  .head {
    margin: 0;
    padding: 0 4px 6px;
    color: var(--text-secondary);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
    line-height: 18px;
  }
  .fyi {
    border-bottom: 1px solid var(--border-subtle);
    padding: 10px 4px;
  }
</style>
