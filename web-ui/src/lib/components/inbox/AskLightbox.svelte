<script>
  import { onMount } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * One image at a time over the page. Esc closes, the arrow keys cycle, and
   * the image shows fitted or at full size. A native modal dialog keeps focus
   * inside and sits above every layer.
   *
   * @type {{ images: any[], sources: Record<string, any>, index: number, onClose: () => void }}
   */
  let { images, sources, index = $bindable(0), onClose } = $props();

  let dialog = $state(null);
  let zoomed = $state(false);
  const image = $derived(images[index]);
  const source = $derived(sources[image.id]);
  const many = $derived(images.length > 1);

  function step(delta) {
    index = (index + delta + images.length) % images.length;
    zoomed = false;
  }

  /** Inbox shortcuts (E resolves, J moves) must not reach the page behind. */
  function onKeydown(event) {
    if (event.key === "Tab") return;
    event.stopPropagation();
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    const act = {
      Escape: onClose,
      ArrowLeft: () => many && step(-1),
      ArrowRight: () => many && step(1),
    }[event.key];
    if (!act) return;
    event.preventDefault();
    act();
  }

  onMount(() => {
    const opener = document.activeElement;
    if (dialog.showModal) dialog.showModal();
    else dialog.setAttribute("open", "");
    dialog.focus();
    return () => {
      if (opener?.isConnected) opener.focus?.({ preventScroll: true });
    };
  });
</script>

<svelte:window onkeydowncapture={onKeydown} />

<dialog
  bind:this={dialog}
  tabindex="-1"
  aria-modal="true"
  aria-label={image.alt}
  data-ask-lightbox
  oncancel={(event) => {
    event.preventDefault();
    onClose();
  }}
>
  <header>
    <span class="title"
      >{#if image.badge}<b>{image.badge}</b>{/if}{image.caption}</span
    >
    {#if many}<span class="count" aria-live="polite"
        >{index + 1} / {images.length}</span
      >{/if}
    <button
      type="button"
      aria-pressed={zoomed}
      disabled={!source?.src}
      onclick={() => (zoomed = !zoomed)}
      >{zoomed ? "Fit to screen" : "Full size"}</button
    >
    <button type="button" aria-label="Close" onclick={onClose}
      ><Icon name="x" /></button
    >
  </header>
  <!-- The backdrop click is a shortcut; Esc and Close do the same. -->
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class={["stage", { "is-zoomed": zoomed }]}
    onclick={(event) => event.target === event.currentTarget && onClose()}
  >
    {#if source?.src}<img src={source.src} alt={image.alt} />
    {:else}<p>
        {source?.failed ? "Image unavailable" : "Loading image…"}
      </p>{/if}
  </div>
  {#if many}
    <button
      class="step is-prev"
      type="button"
      aria-label="Previous image"
      onclick={() => step(-1)}><Icon name="chevL" /></button
    >
    <button
      class="step is-next"
      type="button"
      aria-label="Next image"
      onclick={() => step(1)}><Icon name="chevR" /></button
    >
  {/if}
</dialog>

<style>
  dialog {
    position: fixed;
    inset: 0;
    width: 100vw;
    max-width: none;
    height: 100dvh;
    max-height: none;
    margin: 0;
    padding: 0;
    border: 0;
    background: rgba(12, 11, 10, 0.94);
    color: #f6f3ee;
    font-size: var(--text-sm);
  }
  dialog[open] {
    display: flex;
    flex-direction: column;
  }
  dialog:focus {
    outline: none;
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--space-12);
    padding: var(--space-10) var(--space-16);
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .title b {
    margin-right: var(--space-8);
    font-weight: var(--weight-semibold);
  }
  .count {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    min-width: 36px;
    min-height: 36px;
    padding: 0 var(--space-10);
    border: 1px solid rgba(246, 243, 238, 0.3);
    border-radius: var(--radius-full);
    background: rgba(12, 11, 10, 0.7);
    color: inherit;
  }
  button:hover {
    border-color: currentColor;
  }
  button:focus-visible {
    outline: 2px solid #f6f3ee;
    outline-offset: 2px;
  }
  .stage {
    display: flex;
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 0 var(--space-16) var(--space-16);
  }
  .stage > :global(*) {
    margin: auto;
  }
  .stage img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }
  .stage.is-zoomed img {
    flex: none;
    max-width: none;
    max-height: none;
  }
  .step {
    position: absolute;
    top: 50%;
    min-height: 44px;
    min-width: 44px;
    margin-top: -22px;
  }
  .is-prev {
    left: var(--space-12);
  }
  .is-next {
    right: var(--space-12);
  }
</style>
