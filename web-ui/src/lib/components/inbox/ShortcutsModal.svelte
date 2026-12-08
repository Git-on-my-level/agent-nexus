<script>
  import { modSymbol } from "$lib/keyboardHints.js";
  import { SHORTCUT_SHEET } from "$lib/inboxThreadShortcuts.js";
  import InboxModal from "./InboxModal.svelte";

  /** @type {{ onClose: () => void }} */
  let { onClose } = $props();

  const keysFor = (combo) =>
    (combo === "/" ? [combo] : combo.split(" / ")).map((k) =>
      k === "Mod" ? modSymbol() : k,
    );
</script>

<InboxModal title="Keyboard shortcuts" narrow {onClose}>
  <dl class="shortcuts">
    {#each SHORTCUT_SHEET as [combo, what] (combo)}
      <dt>
        {#each keysFor(combo) as k (k)}<kbd>{k}</kbd>{/each}
      </dt>
      <dd>{what}</dd>
    {/each}
  </dl>
</InboxModal>
