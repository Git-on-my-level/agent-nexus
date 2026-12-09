<script>
  import Button from "$lib/components/Button.svelte";

  let {
    title,
    helper = "",
    actionLabel = "",
    actionHref = "",
    onclick = undefined,
    class: className = "",
  } = $props();
</script>

<div
  class="rounded-md border border-edge bg-sunken px-6 py-8 text-center {className}"
>
  {#if title}
    <h2 class="text-subtitle text-primary">{title}</h2>
  {/if}
  {#if helper}
    <!-- Helpers can quote user input (a search query): wrap, do not clip. -->
    <p
      class="mx-auto mt-1.5 max-w-md text-meta text-secondary [overflow-wrap:anywhere]"
    >
      {helper}
    </p>
  {/if}
  {#if actionLabel && (actionHref || onclick)}
    <div class="mt-4">
      <Button variant="primary" href={actionHref || undefined} {onclick}>
        {actionLabel}
      </Button>
    </div>
  {/if}
</div>
