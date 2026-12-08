<script>
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * One sentence that needs attention: tone `neutral`, `warn` or `danger`,
   * an optional action, dismissible when informational. Replaces the
   * always-red Banner for anything that is not a failure.
   * @type {{ tone?: "neutral" | "warn" | "danger", icon?: string, onDismiss?: () => void, actions?: import("svelte").Snippet, children?: import("svelte").Snippet, role?: string }}
   */
  let {
    tone = "neutral",
    icon = "",
    onDismiss,
    actions,
    children,
    role = undefined,
  } = $props();
  const glyph = $derived(icon || (tone === "neutral" ? "spark" : "alert"));
</script>

<div
  class="pg-callout {tone === 'neutral' ? '' : `is-${tone}`}"
  role={role ?? (tone === "danger" ? "alert" : "status")}
>
  <Icon name={glyph} />
  <div class="pg-callout-body">{@render children?.()}</div>
  {#if actions || onDismiss}
    <div class="pg-callout-actions">
      {@render actions?.()}
      {#if onDismiss}
        <button
          class="pg-callout-dismiss"
          type="button"
          aria-label="Dismiss"
          onclick={onDismiss}><Icon name="x" /></button
        >
      {/if}
    </div>
  {/if}
</div>
