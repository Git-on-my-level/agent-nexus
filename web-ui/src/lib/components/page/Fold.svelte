<script>
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * One quiet row that hides a long tail: `Show 346 quiet agents ›` /
   * `Hide`. With `storageKey` the open state is remembered per page in
   * localStorage (best effort: private windows and blocked storage simply
   * start closed).
   * @type {{ label: string, sub?: string, hideLabel?: string, storageKey?: string, open?: boolean, children?: import("svelte").Snippet }}
   */
  let {
    label,
    sub = "",
    hideLabel = "Hide",
    storageKey = "",
    open = $bindable(false),
    children,
  } = $props();

  const KEY = $derived(storageKey ? `anx.fold.${storageKey}` : "");

  // With a storageKey the remembered state wins over the initial `open`,
  // read once when the fold mounts (not on every change).
  let restored = false;
  $effect(() => {
    if (!KEY || restored) return;
    restored = true;
    try {
      if (globalThis.localStorage?.getItem(KEY) === "1") open = true;
    } catch {
      /* Storage unavailable: keep the initial state. */
    }
  });

  function toggle() {
    open = !open;
    if (!KEY) return;
    try {
      if (open) globalThis.localStorage?.setItem(KEY, "1");
      else globalThis.localStorage?.removeItem(KEY);
    } catch {
      /* The state still applies for this view. */
    }
  }
</script>

<button class="pg-fold" type="button" aria-expanded={open} onclick={toggle}>
  {#if open}
    <span>{hideLabel}</span><Icon name="chevU" />
  {:else}
    <span>{label}</span>{#if sub}<span class="pg-fold-sub">{sub}</span
      >{/if}<Icon name="chevR" />
  {/if}
</button>
{#if open}{@render children?.()}{/if}
