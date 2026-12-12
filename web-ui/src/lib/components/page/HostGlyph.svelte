<script>
  import { hostHue, hostKind } from "$lib/agentIdentity.js";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * A machine's device glyph (laptop, desktop or server) tinted with the
   * host's own hue. Decorative: the host's name is always said in text or
   * in the surrounding element's accessible name.
   * @type {{ host: string, display?: string, size?: "sm" | "xs" }}
   */
  let { host, display = "", size = "sm" } = $props();
  const kind = $derived(hostKind(host, display));
  const hue = $derived(hostHue(host));
</script>

<span
  class="host-glyph is-{size}"
  style="--host-tint: var(--host-{hue})"
  data-host-kind={kind}
  aria-hidden="true"><Icon name={kind} /></span
>
