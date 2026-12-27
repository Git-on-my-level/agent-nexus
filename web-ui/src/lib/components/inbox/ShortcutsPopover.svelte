<script>
  import { onMount, tick } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { modSymbol } from "$lib/keyboardHints.js";
  import { SHORTCUT_GROUPS, shortcutKeys } from "$lib/inboxThreadShortcuts.js";

  /**
   * The `?` cheat sheet: a small non-modal panel in the corner, so triage
   * keys (J/K, numbers, E/S/R) keep working while it is open. `?` or Esc
   * closes it, as does a click outside; focus returns where it was.
   *
   * @type {{ onClose: () => void, canCompose?: boolean }}
   */
  let { onClose, canCompose = true } = $props();

  let panel = $state(null);
  const mod = modSymbol();

  function onKeydown(event) {
    if (event.defaultPrevented) return;
    const tag = String(event.target?.tagName ?? "").toLowerCase();
    if (tag === "input" || tag === "textarea") return;
    if (event.key === "Escape" || event.key === "?") {
      event.preventDefault();
      event.stopPropagation();
      onClose();
    }
  }

  function onPointerDown(event) {
    if (panel && !panel.contains(event.target)) {
      if (event.target?.closest?.("[data-shortcuts-toggle]")) return;
      onClose();
    }
  }

  onMount(() => {
    const opener = document.activeElement;
    void tick().then(() => panel?.focus({ preventScroll: true }));
    return () => {
      if (opener && opener !== document.body && document.contains(opener))
        opener.focus?.({ preventScroll: true });
    };
  });
</script>

<svelte:window onkeydowncapture={onKeydown} onpointerdown={onPointerDown} />

<div
  class="shortcuts-pop ui-pop-in"
  role="dialog"
  aria-modal="false"
  aria-label="Keyboard shortcuts"
  tabindex="-1"
  bind:this={panel}
  data-component="ShortcutsPopover"
>
  <header class="shortcuts-pop-head">
    <h2><Icon name="keyboard" />Keyboard shortcuts</h2>
    <button
      class="icon-btn"
      type="button"
      aria-label="Close keyboard shortcuts"
      onclick={onClose}><Icon name="x" /></button
    >
  </header>
  <div class="shortcuts-pop-body">
    {#each SHORTCUT_GROUPS as group (group.title)}
      <section class="shortcuts-group">
        <h3>{group.title}</h3>
        <dl>
          {#each group.items as [combo, what] (combo)}
            {#if combo !== "C" || canCompose}
              <div class="shortcuts-item">
                <dt>
                  {#each shortcutKeys(combo, mod) as k (k)}<kbd>{k}</kbd>{/each}
                </dt>
                <dd>{what}</dd>
              </div>
            {/if}
          {/each}
        </dl>
      </section>
    {/each}
  </div>
</div>
