<script>
  import { compactHost, shortHost } from "$lib/agentIdentity.js";
  import Dot from "./Dot.svelte";
  import HostGlyph from "./HostGlyph.svelte";
  import Tag from "./Tag.svelte";

  /**
   * A machine, as a quiet tag: a device glyph tinted with the host's own hue,
   * then the compact label (`macbook-pro`, never `davids-macbook-…`). The
   * full slug is in the tooltip. `peers` (from `compactHostLabels`) keeps
   * labels distinct when several hosts share a surface. `dot` adds a state
   * dot (bridge state on the Agents page); `count` trails the label.
   * @type {{ host: string, display?: string, peers?: Map<string, string> | null, strong?: boolean, tone?: string, dot?: string | null, count?: number | null, title?: string, onclick?: (event: MouseEvent) => void, pressed?: boolean }}
   */
  let {
    host,
    display = "",
    peers = null,
    strong = false,
    tone = "",
    dot = null,
    count = null,
    title = "",
    onclick,
    pressed,
  } = $props();
  const label = $derived(peers?.get(host) ?? compactHost(host, display));
  const text = $derived(count == null ? label : `${label} ${count}`);
  const alias = $derived(shortHost(host, display));
  const fullTitle = $derived(
    alias && alias !== shortHost(host) ? `${alias} · ${host}` : host,
  );
</script>

{#if host}
  <Tag
    {text}
    {tone}
    {strong}
    tail={count == null}
    title={title || fullTitle}
    {onclick}
    {pressed}
  >
    {#if dot !== null}<Dot tone={dot} />{/if}<HostGlyph {host} {display} />
  </Tag>
{/if}
