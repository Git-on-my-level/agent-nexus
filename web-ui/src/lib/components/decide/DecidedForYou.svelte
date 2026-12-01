<script>
  let { answers = [], href = (path) => path } = $props();
</script>

<details class="space-y-2 text-meta">
  <summary class="cursor-pointer font-medium"
    >Decided for you · {answers.length}</summary
  >
  <ul class="divide-y divide-line-subtle">
    {#each answers as item (item.event_ref)}
      <li class="space-y-1 py-2">
        <p class="font-medium">{item.title}</p>
        <p>{item.answer}</p>
        <div class="flex flex-wrap gap-x-3 text-fg-muted">
          {#if item.basis === "default"}
            <span>Default at the deadline</span>
          {:else if item.basis?.startsWith("ruling:")}
            <a
              class="ui-prose-link"
              href={`#revoke-${encodeURIComponent(item.basis.slice(7))}`}
              >{item.basis.slice(7)}</a
            >
          {/if}
          {#if item.thread_id}
            <a
              class="ui-prose-link"
              href={href(`/threads/${encodeURIComponent(item.thread_id)}`)}
              >Reply to asker</a
            >
          {/if}
        </div>
      </li>
    {/each}
  </ul>
</details>
