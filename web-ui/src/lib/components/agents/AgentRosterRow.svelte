<script>
  import { goto } from "$app/navigation";

  import { tooltip } from "$lib/actions/tooltip.js";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import AgentStateDot from "$lib/components/agents/AgentStateDot.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import {
    agentRuntimeLabel,
    handleRestatesAgentName,
    isQuietAgentState,
    taskPath,
  } from "$lib/agentPresence.js";

  /**
   * One agent as a single line: state dot · name · machine tag · what it is
   * doing · how long. The host prints once, as a quiet tag; the handle and
   * runtime live in the name's tooltip. The row opens the agent page; a
   * waiting row's "Answer" opens the Inbox item (the Inbox is where asks are
   * answered).
   *
   * `showHost` is false inside a machine group, where the tag would repeat
   * the group heading; `strongHost` raises the tag when another visible
   * agent shares this name; `peers` keeps host labels distinct on the page.
   */
  let {
    agent,
    model,
    href = "",
    workspaceHref = (path) => path,
    selected = false,
    showHost = true,
    strongHost = false,
    peers = null,
    onselect = () => {},
  } = $props();

  let identity = $derived(
    parseAgentIdentity({
      ...agent,
      display: agent.display_name,
      host: agent.host_slug,
    }),
  );
  let runtime = $derived(agentRuntimeLabel(agent));
  let name = $derived(agent.display_name || agent.handle);
  // A handle that only restates "name on host" is the same fact twice. One
  // that says something new ("legacy.bot") keeps a quiet tag of its own.
  let showHandle = $derived(
    Boolean(agent.handle) && !handleRestatesAgentName(name, agent.handle),
  );
  let linkTitle = $derived(
    [agent.handle ? `${name} · @${agent.handle}` : name, runtime]
      .filter(Boolean)
      .join(" · "),
  );
  let taskHref = $derived(
    model.task?.ref ? workspaceHref(taskPath(model.task.ref)) : "",
  );
  let askHref = $derived(model.ask ? workspaceHref(model.ask.href) : "");

  function openRow(event) {
    // Links inside the row keep their own destination.
    if (event.target instanceof Element && event.target.closest("a, button")) {
      return;
    }
    if (event.metaKey || event.ctrlKey) {
      window.open(href, "_blank", "noopener");
      return;
    }
    onselect();
    void goto(href);
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="pg-row is-interactive agent-row"
  class:agent-row--selected={selected}
  class:agent-row--quiet={isQuietAgentState(model.state)}
  data-agent-row={agent.handle}
  data-agent-state={model.state}
  aria-current={selected ? "true" : undefined}
  onclick={openRow}
>
  <span class="pg-row-lead"><AgentStateDot state={model.state} /></span>
  <a
    class="pg-row-title hover:underline"
    {href}
    data-agent-link
    title={linkTitle}
    translate="no"
    onfocus={onselect}>{identity.name}</a
  >
  <span class="pg-row-tags">
    {#if showHost && identity.host}<HostTag
        host={identity.host}
        display={agent.host_display ?? ""}
        {peers}
        strong={strongHost}
      />{/if}
    {#if showHandle}<span class="pg-tag" data-agent-handle
        ><span class="pg-tag-text">@{agent.handle}</span></span
      >{/if}
  </span>
  <span class="pg-row-detail">
    {#if model.ask}
      <a class="text-primary hover:underline" href={askHref} data-agent-ask-link
        >{model.ask.title}</a
      >{#if model.ask.subjectTitle}<span class="text-tertiary"
          >{" · "}on {model.ask.subjectTitle}</span
        >{/if}{#if model.moreAsks}<span class="text-tertiary"
          >{" · "}{model.moreAsks} more open</span
        >{/if}
    {:else}
      {#if model.task && taskHref}<a class="hover:underline" href={taskHref}
          >{model.task.title}</a
        >{:else if model.headline}<span>{model.headline}</span
        >{/if}{#if model.note}<span class="text-tertiary" data-agent-note
          >{model.task || model.headline ? " · " : ""}“{model.note.text}”</span
        >{:else if model.task && model.state === "stale"}<span
          class="text-tertiary">{" · "}{model.headline}</span
        >{/if}
    {/if}
  </span>
  <span class="pg-row-meta" use:tooltip={model.durationTitle || ""}
    >{model.duration}</span
  >
  <span class="pg-row-trailing">
    {#if model.ask}
      <a
        class="agent-row__answer"
        href={askHref}
        data-agent-inbox-link
        aria-label="Answer in Inbox"
        use:tooltip={"Answer in Inbox (I)"}>Answer ›</a
      >
    {/if}
  </span>
</div>

<style>
  .agent-row {
    cursor: pointer;
  }
  .agent-row--selected {
    background: var(--bg-selected);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  /* Not running and nothing waiting: quieter than the rows that matter. */
  .agent-row--quiet .pg-row-title {
    font-weight: var(--weight-regular);
    color: var(--text-secondary);
  }
  .agent-row__answer {
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    color: var(--accent-text);
    white-space: nowrap;
  }
  .agent-row__answer:hover {
    text-decoration: underline;
  }
</style>
