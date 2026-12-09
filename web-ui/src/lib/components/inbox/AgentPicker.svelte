<script>
  import { onMount, tick, untrack } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import {
    PICKER_SEARCH_DEBOUNCE_MS,
    mergeSearchHits,
    pickerGroups,
    searchNote,
  } from "$lib/agentPickerModel.js";
  import { ambiguousNames, parseAgentIdentity } from "$lib/agentIdentity.js";
  import { PRESENCE, presenceOf } from "$lib/inboxThreadModel.js";

  /**
   * The compact agent picker: one 32px row per agent (dot · short name ·
   * quiet host tag), online first, offline folded into one row, a filter
   * once the roster is long, and an honest note when the server capped it.
   * Past the cap (`truncated`), typing also searches the whole roster on the
   * server through `search` after a short pause.
   *
   * `mode="list"` is the `To` menu and the New thread recipient field.
   * `mode="mention"` is the `@` menu: the textarea drives the query and the
   * active row, so this renders rows only and never takes focus.
   *
   * @type {{
   *   agents: any[],
   *   mode?: "list" | "mention",
   *   label?: string,
   *   selectedId?: string,
   *   ownerId?: string,
   *   ids?: string[],
   *   activeIndex?: number,
   *   onPick: (id: string) => void,
   *   footer?: import("svelte").Snippet,
   *   total?: number | null,
   *   truncated?: boolean,
   *   search?: ((q: string, opts: { signal: AbortSignal }) => Promise<{ agents: any[], total: number, truncated: boolean } | null>) | null,
   * }}
   */
  let {
    agents,
    mode = "list",
    label = "Send to",
    selectedId = "",
    ownerId = "",
    ids = [],
    activeIndex = 0,
    onPick,
    footer,
    total = null,
    truncated = false,
    search = null,
  } = $props();

  let q = $state("");
  /** @type {{ q: string, agents: any[], total: number, truncated: boolean } | null} */
  let remote = $state(null);
  const needle = $derived(q.trim());
  const searching = $derived(
    mode !== "mention" && Boolean(search) && truncated && Boolean(needle),
  );
  const hits = $derived(searching && remote?.q === needle ? remote : null);

  $effect(() => {
    const term = needle;
    if (!searching || untrack(() => remote?.q) === term) return;
    const abort = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const found = await search?.(term, { signal: abort.signal });
        if (!abort.signal.aborted && found) remote = { q: term, ...found };
      } catch {
        // The cached roster still filters locally; a failed search adds nothing.
      }
    }, PICKER_SEARCH_DEBOUNCE_MS);
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  });
  let showOffline = $state(false);
  let filterEl = $state(null);
  let root = $state(null);

  const model = $derived(
    pickerGroups(hits ? mergeSearchHits(agents, hits.agents) : agents, {
      q,
      pinnedId: selectedId,
      ownerId,
      showOffline,
      total: hits ? null : total,
    }),
  );
  const note = $derived(
    !searching
      ? model.truncated
      : searchNote({
          pending: !hits,
          count: hits?.agents.length ?? 0,
          total: hits?.total ?? 0,
          truncated: hits?.truncated ?? false,
          rosterTotal: total,
        }),
  );
  const mentionRows = $derived.by(() => {
    if (mode !== "mention") return [];
    const ambiguous = ambiguousNames(agents);
    return ids
      .map((id) => agents.find((a) => a.id === id))
      .filter(Boolean)
      .map((a) => {
        const id = parseAgentIdentity(a);
        return {
          agent: a,
          ...id,
          strong: ambiguous.has(id.name.toLowerCase()),
        };
      });
  });

  function title(row) {
    const p = presenceOf(row.agent).label;
    return `${row.full} · ${row.agent?.active_run ? "working" : p}`;
  }

  function onFilterKey(event) {
    if (event.key === "Enter") {
      event.preventDefault();
      const first = model.visible[0];
      if (first) onPick(first.id);
    }
  }

  onMount(() => {
    if (mode === "mention") return;
    void tick().then(() => {
      if (filterEl) filterEl.focus({ preventScroll: true });
      else
        root
          ?.querySelector(".menu-item[aria-checked='true'], .menu-item")
          ?.focus({ preventScroll: true });
    });
  });
</script>

{#snippet agentRow(row, checked, active, mention)}
  <button
    class="menu-item picker-row"
    class:is-active={active}
    type="button"
    role={mention ? "menuitem" : "menuitemradio"}
    aria-checked={mention ? undefined : checked}
    tabindex={mention ? -1 : undefined}
    title={title(row)}
    onmousedown={mention ? (event) => event.preventDefault() : undefined}
    onclick={() => onPick(row.id)}
  >
    <i class="dot {presenceOf(row.agent).dot}" aria-hidden="true"></i>
    <span class="picker-name" translate="no">{row.name}</span>
    {#if row.host}<HostTag
        host={row.host}
        display={row.hostLabel}
        strong={row.strong}
      />{/if}
    <span class="picker-trail">
      {#if row.agent?.active_run}<span class="picker-working">working</span
        >{:else if !row.host && presenceOf(row.agent) === PRESENCE.online_webhook}<span
          class="picker-transport">webhook</span
        >{/if}
      {#if checked}<Icon name="check" class="is-check" />{/if}
    </span>
  </button>
{/snippet}

<div class="picker" data-component="AgentPicker" bind:this={root}>
  {#if mode === "mention"}
    <div class="menu-label">Loop someone in</div>
    <div class="picker-body">
      {#each mentionRows as row, i (row.id)}
        {@render agentRow(row, false, i === activeIndex, true)}
      {/each}
    </div>
  {:else}
    <div class="picker-head">
      <span class="menu-label">{label}</span>
      {#if model.showFilter}
        <span class="picker-filter">
          <Icon name="search" />
          <input
            bind:this={filterEl}
            bind:value={q}
            type="search"
            placeholder="Filter agents…"
            aria-label="Filter agents"
            autocomplete="off"
            spellcheck="false"
            onkeydown={onFilterKey}
          />
        </span>
      {/if}
    </div>
    <div class="picker-body">
      {#each model.groups as group (group.id)}
        {#if group.id === "offline" && group.collapsed}
          <div class="menu-sep"></div>
          <button
            class="menu-item picker-fold"
            type="button"
            aria-expanded="false"
            onclick={() => (showOffline = true)}
          >
            <i class="dot is-off" aria-hidden="true"></i>
            <span class="picker-name">Offline · {group.rows.length}</span>
            <Icon name="chevR" />
          </button>
        {:else}
          {#if group.label}<div class="picker-group">
              {group.label}{#if group.id === "offline"}
                · {group.rows.length}{/if}
            </div>{/if}
          {#each group.rows as row (row.id)}
            {@render agentRow(row, row.id === selectedId, false, false)}
          {/each}
        {/if}
      {:else}
        <p class="picker-empty">
          {searching && !hits
            ? "Searching…"
            : q
              ? `No agent matches “${q}”.`
              : "No agents yet."}
        </p>
      {/each}
    </div>
    {#if note}<p class="picker-foot" aria-live="polite">{note}</p>{/if}
  {/if}
  {@render footer?.()}
</div>
