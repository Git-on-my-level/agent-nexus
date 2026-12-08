<script>
  import { onMount, tick } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * Modal shell: scrim, focus trap, Escape to close, focus returns to the
   * opener. Children render the body; `footer` the actions.
   * @type {{
   *   title: string,
   *   sub?: string,
   *   narrow?: boolean,
   *   onClose: () => void,
   *   children: import("svelte").Snippet,
   *   footer?: import("svelte").Snippet,
   * }}
   */
  let { title, sub = "", narrow = false, onClose, children, footer } = $props();

  let dialog = $state(null);
  const id = `nx-modal-${Math.random().toString(36).slice(2, 8)}`;

  const focusables = () => [
    ...(dialog?.querySelectorAll(
      'button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex]:not([tabindex="-1"])',
    ) ?? []),
  ];

  function onKeydown(event) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClose();
      return;
    }
    if (event.key !== "Tab") return;
    const list = focusables();
    if (!list.length) return;
    const first = list[0];
    const last = list[list.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }

  onMount(() => {
    const opener = document.activeElement;
    void tick().then(() => {
      const target =
        dialog?.querySelector("[data-autofocus]") ?? focusables()[0];
      target?.focus({ preventScroll: true });
    });
    return () => {
      if (opener && document.contains(opener))
        opener.focus?.({ preventScroll: true });
    };
  });
</script>

<div
  class="modal-root is-open"
  role="presentation"
  onclick={(event) => event.target === event.currentTarget && onClose()}
>
  <div
    bind:this={dialog}
    class="modal"
    class:is-narrow={narrow}
    role="dialog"
    aria-modal="true"
    aria-labelledby="{id}-title"
    tabindex="-1"
    onkeydown={onKeydown}
  >
    <div class="modal-head">
      <h2 id="{id}-title">{title}</h2>
      <button
        class="icon-btn"
        type="button"
        aria-label="Close"
        onclick={onClose}><Icon name="x" /></button
      >
    </div>
    {#if sub}<p class="modal-sub">{sub}</p>{/if}
    {@render children()}
    {#if footer}<div class="modal-foot">{@render footer()}</div>{/if}
  </div>
</div>
