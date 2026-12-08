<script>
  /**
   * A segmented toggle on the sunken track (`.pg-segmented`): Watch's
   * List/Lanes, List/Board and the Trends period. `group` attributes land on
   * the group (its data hook), and each option may carry its own `attrs`.
   * @type {{
   *   label: string,
   *   options: Array<{ key: string | number, text: string, ariaLabel?: string, attrs?: Record<string, any> }>,
   *   value: string | number,
   *   onSelect: (key: string | number) => void,
   *   group?: Record<string, any>,
   * }}
   */
  let { label, options, value, onSelect, group = {} } = $props();
</script>

<div class="pg-segmented toggle" role="group" aria-label={label} {...group}>
  {#each options as option (option.key)}
    <button
      type="button"
      aria-pressed={value === option.key}
      aria-label={option.ariaLabel}
      onclick={() => onSelect(option.key)}
      {...option.attrs}>{option.text}</button
    >
  {/each}
</div>

<style>
  .toggle > button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  /* A comfortable touch target on phones. */
  @media (max-width: 767px) {
    .toggle > button {
      height: 36px;
    }
  }
</style>
