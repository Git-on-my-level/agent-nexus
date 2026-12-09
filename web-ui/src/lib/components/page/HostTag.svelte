<script>
  import { shortHost } from "$lib/agentIdentity.js";
  import Dot from "./Dot.svelte";
  import Tag from "./Tag.svelte";

  /**
   * A machine, as a quiet tag: the short label shows, the full host is in
   * the tooltip. `dot` adds a state dot (bridge state on the Agents page);
   * `count` trails the label.
   * @type {{ host: string, display?: string, strong?: boolean, tone?: string, dot?: string | null, count?: number | null, title?: string, onclick?: (event: MouseEvent) => void, pressed?: boolean }}
   */
  let {
    host,
    display = "",
    strong = false,
    tone = "",
    dot = null,
    count = null,
    title = "",
    onclick,
    pressed,
  } = $props();
  const label = $derived(shortHost(host, display));
  const text = $derived(count == null ? label : `${label} ${count}`);
</script>

{#if host}
  <Tag {text} {tone} {strong} title={title || host} {onclick} {pressed}>
    {#if dot !== null}<Dot tone={dot} />{/if}
  </Tag>
{/if}
