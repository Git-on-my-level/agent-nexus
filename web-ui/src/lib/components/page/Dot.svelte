<script>
  /**
   * 7px presence/state dot shared with the Inbox. Tones: `accent` (online),
   * `ring` (answers on check-in), `live` (working), `warn`, `danger`, and ""
   * for a hollow, quiet dot (offline is not an alarm).
   * @type {{ tone?: string, label?: string }}
   */
  let { tone = "", label = "" } = $props();
</script>

<i
  class="pg-dot {tone ? `is-${tone}` : ''}"
  role={label ? "img" : undefined}
  aria-label={label || undefined}
  aria-hidden={label ? undefined : "true"}
></i>
