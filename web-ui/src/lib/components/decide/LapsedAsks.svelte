<script>
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import { refreshBrief } from "$lib/briefStore.js";
  import { enqueueLocalMutation } from "$lib/mutationOutbox.js";
  import { randomUUID } from "$lib/replayPolicy.js";

  let { asks = [] } = $props();
  let error = $state("");
  const target = (ask) => `ask-reopen:${ask.event_ref}`;

  async function reopen(ask) {
    error = "";
    try {
      const key = randomUUID();
      await enqueueLocalMutation({
        key,
        operation: "asks.reopen",
        target: target(ask),
        title: `Reopen “${ask.title}”`,
        request: {
          id: ask.event_ref,
          body: {
            request_key: key,
            undo: true,
            if_retirement: ask.if_retirement,
          },
        },
      });
    } catch {
      error = "Couldn’t save the reopen request on this device.";
    }
  }

  $effect(() => {
    const confirmed = (event) => {
      if (event.detail?.operation === "asks.reopen") void refreshBrief();
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmed);
  });
</script>

<details class="text-meta text-fg-muted">
  <summary class="cursor-pointer"
    >{asks.length}{asks.length === 50 ? "+" : ""} lapsed {asks.length === 1
      ? "ask"
      : "asks"}</summary
  >
  {#if error}<p role="alert" class="text-danger-text">{error}</p>{/if}
  <ul class="mt-2 space-y-2">
    {#each asks as ask (ask.event_ref)}
      <li class="flex flex-wrap items-center gap-x-3">
        <span>{ask.title}</span>
        <button type="button" class="ui-prose-link" onclick={() => reopen(ask)}
          >Reopen</button
        >
        <MutationSendStatus target={target(ask)} />
      </li>
    {/each}
  </ul>
</details>
