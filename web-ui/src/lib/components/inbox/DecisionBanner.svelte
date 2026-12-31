<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Calm in-place confirmation after a pick, send or move. Never navigates:
   * Undo, Mark resolved and Next are the reader's choice.
   * @type {{ banner: any }}
   */
  let { banner } = $props();

  const { store, actions } = inboxContext();
</script>

<div
  class={[
    "decision-banner",
    {
      "is-warn": banner.tone === "warn",
      "is-entering": banner.fresh,
    },
  ]}
  data-component="DecisionBanner"
  role="status"
>
  <Icon name={banner.tone === "warn" ? "clock" : "done"} />
  <span class="decision-banner-text">{banner.text}</span>
  <span class="decision-banner-actions">
    {#if banner.retryTransition}
      <button class="text-btn" type="button" onclick={banner.retryTransition}
        >Retry</button
      >
    {/if}
    {#if banner.undo || banner.inverse}
      <button
        class="text-btn"
        type="button"
        onclick={() => void actions.undo(banner.key)}
      >
        <Icon name="undo" />Undo
      </button>
    {/if}
    {#if banner.retry}
      <button
        class="text-btn"
        type="button"
        onclick={() => void actions.retry(banner)}
      >
        <Icon name="run" />Retry
      </button>
    {/if}
    {#if banner.resolve}
      <button
        class="text-btn"
        type="button"
        onclick={() => void actions.resolve(banner.key)}
      >
        <Icon name="check" />Mark resolved
      </button>
    {/if}
    {#if banner.next}
      <button
        class="btn btn-sm btn-ghost"
        type="button"
        title="Next thread"
        onclick={() => store.next()}
      >
        Next<Icon name="arrowR" />
      </button>
    {/if}
  </span>
</div>
