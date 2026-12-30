<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * A follow-up that came back unanswered: what happened, then the three
   * ways on. Nudge writes another reply, Wait longer snoozes the thread and
   * Decide now goes to the options.
   *
   * @type {{ row: any, overdue: { reason: string, text: string }, canDecide: boolean, onNudge: () => void, onDecide: () => void }}
   */
  let { row, overdue, canDecide, onNudge, onDecide } = $props();

  const { openMenu } = inboxContext();
</script>

<div
  class="overdue-notice"
  role="status"
  data-component="OverdueNotice"
  data-overdue={overdue.reason}
>
  <Icon name="clock" />
  <span class="overdue-notice-text">{overdue.text}</span>
  <span class="overdue-notice-actions">
    <button class="btn btn-sm" type="button" onclick={onNudge}>Nudge</button>
    <button
      class="btn btn-sm"
      type="button"
      aria-haspopup="menu"
      onclick={(event) =>
        openMenu("snooze", event.currentTarget, { key: row.key })}
      >Wait longer</button
    >
    {#if canDecide}
      <button class="btn btn-sm" type="button" onclick={onDecide}
        >Decide now</button
      >
    {/if}
  </span>
</div>
