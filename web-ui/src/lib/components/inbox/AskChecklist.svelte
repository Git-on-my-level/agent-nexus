<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    VERDICTS,
    checklistItems,
    pickedVerdicts,
    verdictDraftKey,
    verdictOf,
    withRecommended,
  } from "$lib/inboxChecklist.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * An ask's checklist. Each item takes one verdict, and nothing is sent
   * until every item has one. The agent's recommendation is marked, never
   * preselected. Once decided, each item shows its sealed verdict.
   *
   * @type {{ entry: any, rowKey: string, open: boolean, decision?: any, note?: () => string }}
   */
  let { entry, rowKey, open, decision = null, note = () => "" } = $props();

  const { store, actions } = inboxContext();
  const groupId = $props.id();

  const items = $derived(checklistItems(entry));
  const draftKey = $derived(verdictDraftKey(entry));
  const draft = $derived(
    pickedVerdicts(items, store.itemVerdicts[draftKey] ?? {}),
  );
  // While a send is in flight, the reader's own picks stand in for the answer.
  const sending = $derived(store.picks[entry.id] !== undefined);
  const sealed = $derived(sending ? draft : (decision?.item_verdicts ?? {}));
  const done = $derived(Object.keys(draft).length);
  const ready = $derived(done === items.length);
  const recommended = $derived(items.filter((i) => i.recommended));
  const applied = $derived(
    recommended.every((i) => draft[i.id] === i.recommended),
  );

  function save(verdicts) {
    if (open)
      store.itemVerdicts = { ...store.itemVerdicts, [draftKey]: verdicts };
  }
  const choose = (id, value) => save({ ...draft, [id]: value });

  function submit() {
    if (open && ready) void actions.decideItems(rowKey, entry, draft, note());
  }

  /** Arrow keys move and select within one item, as a radio group does. */
  function onKeydown(event, id) {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[
      event.key
    ];
    if (!step || event.metaKey || event.ctrlKey || event.altKey) return;
    const radios = [...event.currentTarget.querySelectorAll('[role="radio"]')];
    const at = radios.indexOf(event.target);
    if (at < 0) return;
    event.preventDefault();
    const next = (at + step + radios.length) % radios.length;
    radios[next].focus();
    choose(id, VERDICTS[next].value);
  }
</script>

<div class={["ask-checklist", { "is-sealed": !open }]} data-ask-checklist>
  <ul>
    {#each items as item, i (item.id)}
      {@const verdict = verdictOf(open ? draft[item.id] : sealed[item.id])}
      {@const advice = verdictOf(item.recommended)}
      <li data-checklist-item={item.id}>
        <div class="item-text">
          <span class="item-label" id="{groupId}-{i}">{item.label}</span>
          {#if item.detail}<span class="item-detail">{item.detail}</span>{/if}
          {#if item.consequence}<span class="item-consequence"
              ><Icon name="arrowR" />{item.consequence}</span
            >{/if}
          {#if open && advice}<span
              class="item-advice"
              id="{groupId}-{i}-advice"
              ><Icon name="check" />Recommended: {advice.label}</span
            >{/if}
        </div>
        {#if open}
          <div
            class="verdicts"
            role="radiogroup"
            tabindex="-1"
            aria-labelledby="{groupId}-{i}"
            aria-describedby={advice ? `${groupId}-${i}-advice` : undefined}
            onkeydown={(event) => onKeydown(event, item.id)}
          >
            {#each VERDICTS as v, n (v.value)}
              <button
                type="button"
                role="radio"
                aria-checked={verdict === v}
                tabindex={verdict === v || (!verdict && n === 0) ? 0 : -1}
                class={{ "is-recommended": advice === v }}
                data-verdict={v.value}
                onclick={() => choose(item.id, v.value)}>{v.label}</button
              >
            {/each}
          </div>
        {:else}
          <span
            class="verdict-sealed"
            data-verdict={verdict?.value}
            data-sealed-verdict
            >{#if verdict?.value === "approve"}<Icon
                name="check"
              />{/if}{verdict?.sealed ?? "No verdict"}</span
          >
        {/if}
      </li>
    {/each}
  </ul>
  {#if open}
    <div class="checklist-actions">
      {#if recommended.length}
        <button
          class="btn btn-sm"
          type="button"
          disabled={applied}
          onclick={() => save(withRecommended(items, draft))}
          >Apply recommended</button
        >
      {/if}
      <button
        class="btn btn-sm btn-primary"
        type="button"
        disabled={!ready}
        onclick={submit}>Submit verdicts ({done}/{items.length})</button
      >
    </div>
  {/if}
</div>

<style>
  .ask-checklist {
    margin-top: var(--space-12);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--border-default);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
  }
  li {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-8) var(--space-16);
    padding: var(--space-10) var(--space-12);
  }
  li + li {
    border-top: 1px solid var(--border-subtle);
  }
  .item-text {
    display: grid;
    gap: var(--space-2);
    flex: 1 1 260px;
    min-width: 0;
    overflow-wrap: anywhere;
    line-height: var(--leading-snug);
  }
  .item-label {
    color: var(--text-primary);
    font-size: var(--text-md);
    font-weight: var(--weight-medium);
  }
  .item-detail {
    color: var(--text-secondary);
    font-size: var(--text-sm);
    white-space: pre-line;
  }
  .item-consequence,
  .item-advice {
    display: flex;
    align-items: flex-start;
    gap: var(--space-4);
    color: var(--text-secondary);
    font-size: var(--text-xs);
  }
  .item-advice {
    color: var(--accent-text);
  }
  .item-text :global(.icon) {
    flex: none;
    width: 11px;
    height: 11px;
    margin-top: 3px;
  }
  .verdicts {
    display: flex;
    flex: none;
    gap: var(--space-2);
    padding: var(--space-2);
    border-radius: var(--radius-full);
    background: var(--bg-sunken);
  }
  .verdicts button {
    min-height: var(--control-sm);
    padding: 0 var(--space-12);
    border: 1px solid transparent;
    border-radius: var(--radius-full);
    color: var(--text-secondary);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
  }
  .verdicts button:hover {
    color: var(--text-primary);
    background: var(--bg-hover);
  }
  .verdicts button:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .verdicts button.is-recommended {
    border: 1px dashed var(--accent-border);
    color: var(--accent-text);
  }
  .verdicts button[aria-checked="true"],
  .verdict-sealed {
    border: 1px solid var(--border-strong);
    background: var(--bg-elevated);
    color: var(--text-primary);
  }
  .verdicts button[data-verdict="approve"][aria-checked="true"],
  .verdict-sealed[data-verdict="approve"] {
    border-color: var(--accent-border);
    background: var(--accent-bg-strong);
    color: var(--accent-text);
  }
  .verdicts button[data-verdict="reject"][aria-checked="true"],
  .verdict-sealed[data-verdict="reject"] {
    border-color: var(--status-danger-border);
    background: var(--status-danger-bg);
    color: var(--status-danger);
  }
  .verdict-sealed {
    display: inline-flex;
    align-items: center;
    gap: var(--space-4);
    flex: none;
    min-height: 24px;
    padding: 0 var(--space-10);
    border-radius: var(--radius-full);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
  }
  .verdict-sealed:not([data-verdict]) {
    border-color: transparent;
    background: none;
    color: var(--text-tertiary);
  }
  .verdict-sealed :global(.icon) {
    width: 11px;
    height: 11px;
  }
  .checklist-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--space-8);
    margin-top: var(--space-10);
  }
  .checklist-actions button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @media (max-width: 759px) {
    .verdicts {
      flex: 1 1 100%;
    }
    .verdicts button {
      flex: 1;
      min-height: var(--control-lg);
    }
    .checklist-actions button {
      flex: 1;
      min-height: 40px;
    }
  }
</style>
