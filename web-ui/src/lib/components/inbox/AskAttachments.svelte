<script>
  import { untrack } from "svelte";
  import { askImages, comparePair } from "$lib/inboxAttachments.js";
  import AskLightbox from "./AskLightbox.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * The images on an ask: thumbnails, a side-by-side view when there is a
   * before and an after, and a lightbox. Bytes come through the inbox client,
   * because an image tag cannot carry its credentials.
   *
   * @type {{ entry: any, rowKey: string }}
   */
  let { entry, rowKey } = $props();

  const { store } = inboxContext();
  const images = $derived(askImages(entry));
  const pair = $derived(comparePair(images));
  // A poll replaces the entry. Compare ids, so images load only once.
  const ids = $derived(JSON.stringify([...new Set(images.map((i) => i.id))]));
  const client = $derived(store.clientFor(rowKey));

  /** id -> { src } or { failed: true } */
  let loaded = $state.raw({});
  let attempt = $state(0);
  let comparing = $state(false);
  let active = $state(-1);

  $effect(() => {
    void attempt;
    const source = client;
    const wanted = JSON.parse(ids);
    if (!source?.attachment) {
      // A host client without the reader serves images to a plain tag.
      loaded = untrack(() =>
        Object.fromEntries(images.map((i) => [i.id, { src: i.url }])),
      );
      return;
    }
    loaded = {};
    const abort = new AbortController();
    const urls = [];
    for (const id of wanted) {
      source.attachment(id, { signal: abort.signal }).then(
        (blob) => {
          if (abort.signal.aborted) return;
          const src = URL.createObjectURL(blob);
          urls.push(src);
          loaded = { ...loaded, [id]: { src } };
        },
        () => {
          if (!abort.signal.aborted)
            loaded = { ...loaded, [id]: { failed: true } };
        },
      );
    }
    return () => {
      abort.abort();
      for (const url of urls) URL.revokeObjectURL(url);
    };
  });

  const failed = $derived(images.some((i) => loaded[i.id]?.failed));
  const shown = $derived(
    comparing && pair
      ? [pair.before, pair.after]
      : images.map((_, index) => index),
  );
</script>

{#if images.length}
  <div class="ask-attachments" data-ask-attachments>
    {#if pair}
      <button
        class="btn btn-sm"
        type="button"
        aria-pressed={comparing}
        onclick={() => (comparing = !comparing)}
        >Compare side by side</button
      >
    {/if}
    <div
      class={["attachment-grid", { "is-comparing": comparing && pair }]}
      data-attachment-view={comparing && pair ? "compare" : "grid"}
    >
      {#each shown as index (index)}
        {@const image = images[index]}
        {@const state = loaded[image.id]}
        <figure>
          <button
            class="thumb"
            type="button"
            aria-label="Open {image.alt}"
            disabled={!state?.src}
            onclick={() => (active = index)}
          >
            {#if state?.src}
              <img src={state.src} alt={image.alt} decoding="async" />
            {:else}
              <span class="thumb-note"
                >{state?.failed ? "Image unavailable" : "Loading image…"}</span
              >
            {/if}
            {#if image.badge}<span class="badge" data-role={image.role}
                >{image.badge}</span
              >{/if}
          </button>
          {#if image.caption}<figcaption>{image.caption}</figcaption>{/if}
        </figure>
      {/each}
    </div>
    {#if failed}
      <button class="text-btn" type="button" onclick={() => (attempt += 1)}
        >Retry images</button
      >
    {/if}
  </div>
  {#if images[active]}
    <AskLightbox
      {images}
      sources={loaded}
      bind:index={active}
      onClose={() => (active = -1)}
    />
  {/if}
{/if}

<style>
  .ask-attachments {
    display: grid;
    justify-items: start;
    gap: var(--space-8);
    margin-top: var(--space-12);
  }
  .attachment-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: var(--space-10);
    width: 100%;
  }
  .attachment-grid.is-comparing {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  figure {
    min-width: 0;
    margin: 0;
  }
  .thumb {
    position: relative;
    display: block;
    width: 100%;
    aspect-ratio: 4 / 3;
    overflow: hidden;
    border: 1px solid var(--border-default);
    border-radius: var(--radius-md);
    background: var(--bg-sunken);
    cursor: zoom-in;
    transition: border-color var(--dur-2);
  }
  .thumb:hover {
    border-color: var(--border-strong);
  }
  .thumb:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 2px;
  }
  .thumb:disabled {
    cursor: default;
  }
  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: top;
  }
  .is-comparing .thumb {
    aspect-ratio: auto;
    min-height: 120px;
  }
  .is-comparing .thumb img {
    height: auto;
    max-height: 60vh;
    object-fit: contain;
  }
  .thumb-note {
    display: grid;
    place-items: center;
    height: 100%;
    padding: var(--space-8);
    color: var(--text-tertiary);
    font-size: var(--text-xs);
  }
  .badge {
    position: absolute;
    top: var(--space-6);
    left: var(--space-6);
    padding: var(--space-2) var(--space-8);
    border-radius: var(--radius-full);
    background: var(--bg-inverse);
    color: var(--text-inverse);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
  }
  .badge[data-role="after"] {
    background: var(--accent-solid);
    color: #fff;
  }
  figcaption {
    margin-top: var(--space-4);
    color: var(--text-secondary);
    font-size: var(--text-xs);
    line-height: var(--leading-snug);
    overflow-wrap: anywhere;
  }
  @media (max-width: 479px) {
    .attachment-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
