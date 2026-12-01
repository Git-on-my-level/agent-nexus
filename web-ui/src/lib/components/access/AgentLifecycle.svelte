<script>
  import { accessErrorMessage } from "$lib/accessErrors.js";
  import Button from "$lib/components/Button.svelte";

  /**
   * Archive or restore the agent the panel is about. Archive cuts its access
   * now and clears its permissions; its history and name stay. Adapters are
   * never archived here: every session of that tool shares the name.
   */
  let {
    entry,
    canArchive = false,
    disabled = false,
    onarchive = async () => {},
    onrestore = async () => {},
  } = $props();

  let confirming = $state(false);
  let busy = $state(false);
  let error = $state("");

  let archivable = $derived(
    canArchive &&
      !entry.adapter &&
      !entry.archived &&
      entry.status !== "revoked",
  );
  let restorable = $derived(canArchive && entry.status === "archived");

  async function run(action) {
    busy = true;
    error = "";
    try {
      await (action === "archive" ? onarchive(entry) : onrestore(entry));
      confirming = false;
    } catch (cause) {
      error = accessErrorMessage(
        cause,
        action === "archive"
          ? `${entry.name} was not archived.`
          : `${entry.name} was not restored.`,
      );
    } finally {
      busy = false;
    }
  }
</script>

{#if archivable || restorable}
  <section
    class="border-t border-line-subtle pt-4"
    aria-label={`Archive or restore ${entry.name}`}
  >
    {#if restorable}
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <p class="min-w-0 flex-1 text-micro text-fg-muted">
          Archived. Restoring lets {entry.name} act again; it comes back with no permissions.
        </p>
        <Button
          variant="secondary"
          {busy}
          {disabled}
          aria-label={`Restore ${entry.name} on ${entry.hostSlug}`}
          onclick={() => run("restore")}
          >{busy ? "Restoring…" : "Restore"}</Button
        >
      </div>
    {:else if confirming}
      <div
        class="space-y-2 rounded-md bg-bg-soft p-3"
        data-persona-archive-confirm={entry.name}
      >
        <p class="text-micro text-fg">
          Archive {entry.name} on {entry.hostSlug}? It loses access now and its
          permissions are cleared. Its history stays and the name stays reserved
          until you restore it.
        </p>
        <div class="flex flex-wrap gap-2">
          <Button
            variant="destructive"
            {busy}
            {disabled}
            onclick={() => run("archive")}
            >{busy ? "Archiving…" : "Archive"}</Button
          >
          <Button
            variant="ghost"
            disabled={busy}
            onclick={() => (confirming = false)}>Cancel</Button
          >
        </div>
      </div>
    {:else}
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <p class="min-w-0 flex-1 text-micro text-fg-muted">
          Not needed any more? Archiving cuts its access and keeps its history.
        </p>
        <button
          type="button"
          class="inline-flex h-8 items-center rounded px-3 text-micro text-fg-muted transition-colors hover:bg-panel-hover hover:text-fg disabled:opacity-50 max-sm:h-11"
          {disabled}
          aria-label={`Archive ${entry.name}`}
          data-persona-archive={entry.name}
          onclick={() => {
            confirming = true;
            error = "";
          }}>Archive…</button
        >
      </div>
    {/if}
    {#if error}
      <p class="mt-2 text-micro text-danger-text" role="alert">{error}</p>
    {/if}
  </section>
{/if}
