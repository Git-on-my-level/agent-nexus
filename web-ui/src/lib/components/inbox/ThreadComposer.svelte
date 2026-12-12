<script>
  import { tick } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { durableDraft } from "$lib/actions/durableDraft.js";
  import { replyDraftTarget } from "$lib/inboxThreadSend.js";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import {
    compactHostLabels,
    mentionHandle,
    parseAgentIdentity,
  } from "$lib/agentIdentity.js";
  import { mentionMatches } from "$lib/agentPickerModel.js";
  import {
    agentChoiceLabel,
    agentHostLabel,
    mentionQuery,
    nameClashes,
    presenceOf,
    repeatsLastReply,
    stampTime,
  } from "$lib/inboxThreadModel.js";
  import { formatShortcut } from "$lib/keyboardHints.js";
  import { inboxContext } from "./inboxContext.js";
  import RecipientNotice from "./RecipientNotice.svelte";

  /**
   * Docked reply box: one row at rest, grows on focus or with a draft. `To:`
   * shows who gets it and their live state; `@` loops someone in; an offline
   * bridge offers a one-click handoff to an online agent.
   *
   * @type {{ row: any, hasProposal: boolean, decisionVisible: boolean, onJump: () => void, input?: HTMLTextAreaElement | null }}
   */
  let {
    row,
    hasProposal,
    decisionVisible,
    onJump,
    input = $bindable(null),
  } = $props();

  const { store, actions, openMenu, closeMenu, ui } = inboxContext();

  const key = $derived(row.key);
  const draft = $derived(store.drafts[key] ?? "");
  const to = $derived(store.recipientFor(key));
  const presence = $derived(presenceOf(to));
  const who = $derived(parseAgentIdentity(to ?? {}));
  const offline = $derived(to?.wake_state === "offline");
  // Seen recently but nothing can wake it: replies wait for its check-in.
  const checkIn = $derived(to?.wake_state === "answer_only");
  $effect(() => {
    if ((offline || checkIn) && row.workspaceKey)
      void store.ensureAllAgents(row.workspaceKey);
  });
  const agents = $derived(store.agentsFor(row.workspaceKey));
  // Warm the picker roster once the composer is idle, so opening `To` or
  // typing `@` never waits on the first page of agents.
  $effect(() => {
    const workspaceKey = row.workspaceKey;
    if (!workspaceKey) return;
    const warm = () => void store.ensureAllAgents(workspaceKey);
    if (typeof requestIdleCallback === "function") {
      const handle = requestIdleCallback(warm);
      return () => cancelIdleCallback(handle);
    }
    const timer = setTimeout(warm, 300);
    return () => clearTimeout(timer);
  });
  const peers = $derived(compactHostLabels(to ? [...agents, to] : agents));
  const alt = $derived(
    offline || checkIn
      ? agents.find((a) => a.wake_state === "online" && a.id !== to?.id)
      : null,
  );

  /** Point the composer at another agent; the draft stays where it is. */
  function switchTo(id) {
    const next = { ...store.toOverride };
    if (id === row.owner_agent?.id) delete next[key];
    else next[key] = id;
    store.toOverride = next;
  }
  // Same name on another host (`claude` here and there): say which one.
  const altLabel = $derived(
    alt ? agentChoiceLabel(alt, to, agents, peers) : "",
  );
  const altClash = $derived(Boolean(alt) && nameClashes(alt, to, agents));
  const altWho = $derived(parseAgentIdentity(alt ?? {}));
  const whoHost = $derived(agentHostLabel(to, peers));
  const whoLabel = $derived(
    altClash && whoHost ? `${who.name} on ${whoHost}` : who.name,
  );
  const wakeFailed = $derived(row.delivery?.state === "failed");
  const placeholder = $derived(
    wakeFailed
      ? `Add more for ${who.name}… (your reply is saved)`
      : hasProposal && !ui.mobile
        ? "Reply, or add a note to your choice…"
        : `Reply to ${who.name}…`,
  );
  // A draft that repeats the reply already in the thread (a restored copy,
  // or a retype after a failed wake) needs an explicit "Send anyway".
  const repeat = $derived(
    repeatsLastReply(draft, store.details[key]?.detail?.entries),
  );
  const target = $derived(replyDraftTarget(row.workspaceKey, row.thread_id));

  const sendKeys = formatShortcut("Enter");

  let box = $state(null);
  let focused = $state(false);
  let shaking = $state(false);
  const open = $derived(
    focused ||
      Boolean(draft.trim()) ||
      ui.menu?.kind === "to" ||
      ui.menu?.kind === "mention",
  );

  function autosize() {
    if (!input) return;
    input.style.height = "auto";
    input.style.height = `${Math.min(input.scrollHeight, 200)}px`;
  }

  $effect(() => {
    // Keep the textarea (and its saved copy) in step when the store clears it.
    if (input && input.value !== draft) {
      input.value = draft;
      input.dispatchEvent(new Event("input", { bubbles: true }));
    }
    void open;
    void tick().then(autosize);
  });

  function syncMention() {
    const mq = input ? mentionQuery(input.value, input.selectionStart) : null;
    const ids = mq ? mentionMatches(agents, mq.q).map((a) => a.id) : [];
    if (!ids.length) {
      if (ui.menu?.kind === "mention") closeMenu();
      return;
    }
    const idx =
      ui.menu?.kind === "mention"
        ? Math.min(ui.menu.data.idx, ids.length - 1)
        : 0;
    openMenu("mention", box, {
      key,
      ids,
      start: mq.start,
      idx,
      up: true,
      keepFocus: true,
      onPick: pickMention,
    });
  }

  function pickMention(id) {
    const agent = agents.find((a) => a.id === id);
    if (!input || !agent) return;
    const end = input.selectionStart;
    const start = ui.menu?.data?.start ?? end;
    // A handle, not a sentence: `@claude`, or `@claude.host` when the name
    // repeats across machines. mentionedAgentIds still reads the legacy
    // `@claude on host` form for drafts written before.
    const ins = `@${mentionHandle(agent, agents)} `;
    input.value = input.value.slice(0, start) + ins + input.value.slice(end);
    input.dispatchEvent(new Event("input", { bubbles: true }));
    closeMenu();
    input.focus();
    input.setSelectionRange(start + ins.length, start + ins.length);
  }

  function onInput(event) {
    store.setDraft(key, event.currentTarget.value);
    autosize();
    syncMention();
  }

  function onKeydown(event) {
    const m = ui.menu?.kind === "mention" ? ui.menu.data : null;
    if (m && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
      event.preventDefault();
      const n = m.ids.length;
      ui.menu = {
        ...ui.menu,
        data: {
          ...m,
          idx: (m.idx + (event.key === "ArrowDown" ? 1 : -1) + n) % n,
        },
      };
      return;
    }
    if (
      m &&
      (event.key === "Enter" || event.key === "Tab") &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.shiftKey
    ) {
      event.preventDefault();
      pickMention(m.ids[m.idx]);
      return;
    }
    if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
      event.preventDefault();
      send();
    }
  }

  function clearDraft() {
    store.setDraft(key, "");
    input?.focus();
  }

  function send(force = false) {
    if (!to) return;
    const text = (input?.value ?? draft).trim();
    if (repeat && !force) {
      input?.focus();
      return;
    }
    if (!text) {
      shaking = false;
      void tick().then(() => (shaking = true));
      input?.focus();
      return;
    }
    input?.blur();
    void actions.reply(key, text);
  }

  function insertAt() {
    if (!input) return;
    void store.ensureAllAgents(row.workspaceKey);
    input.focus();
    const s = input.selectionStart;
    const pre = input.value.slice(0, s);
    const ins = (pre && !/\s$/.test(pre) ? " " : "") + "@";
    input.value = pre + ins + input.value.slice(s);
    input.setSelectionRange(s + ins.length, s + ins.length);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }
</script>

{#if row.mailbox !== "done"}
  <footer class="composer-dock" data-component="ThreadComposer">
    {#if hasProposal}
      <button
        class="jump-chip"
        class:is-visible={!decisionVisible}
        type="button"
        tabindex={decisionVisible ? -1 : 0}
        onclick={onJump}
      >
        <Icon name="arrowD" /><span>Jump to the decision</span>
      </button>
    {/if}
    <div class="reading-col">
      <div class="composer" class:is-open={open} bind:this={box}>
        <RecipientNotice rowKey={key} workspaceKey={row.workspaceKey} />
        {#if offline}
          <div class="composer-handoff" role="status">
            <Icon name="alert" />
            <p>
              <b translate="no">{who.name}</b>’s bridge{whoHost
                ? ` on ${whoHost}`
                : ""} is offline. Replies queue until it reconnects.
            </p>
            {#if alt}
              <button
                class="btn btn-sm composer-choice"
                type="button"
                aria-label="Hand off to {altLabel}"
                onclick={() => void actions.reroute(alt.id, key)}
              >
                <Icon name="handoff" />Hand off to {altWho.name}
                {#if altClash && altWho.host}<HostTag
                    host={altWho.host}
                    display={alt.host_display}
                    {peers}
                    strong
                  />{/if}
              </button>
            {/if}
          </div>
        {:else if checkIn}
          <div class="composer-notice" role="status">
            <Icon name="clock" />
            <p>
              <b translate="no">{whoLabel}</b> can’t be woken right now. It will
              see your reply at its next check-in.{hasProposal
                ? " Pick a choice above to resolve, or switch To: to an online agent."
                : alt
                  ? " Switch To: to an online agent for a faster answer."
                  : ""}
            </p>
            {#if alt}
              <button
                class="btn btn-sm composer-choice"
                type="button"
                aria-label="Switch to {altLabel}"
                onclick={() => switchTo(alt.id)}
              >
                Switch to {altWho.name}
                {#if altClash && altWho.host}<HostTag
                    host={altWho.host}
                    display={alt.host_display}
                    {peers}
                    strong
                  />{/if}
              </button>
            {/if}
          </div>
        {/if}
        {#if repeat}
          <div class="composer-notice composer-repeat" role="alert">
            <Icon name="alert" />
            <p>
              Identical to your reply at {stampTime(repeat.created_at)}, already
              in the thread.
            </p>
            <button class="btn btn-sm" type="button" onclick={clearDraft}
              >Clear</button
            >
            <button
              class="btn btn-sm"
              type="button"
              data-action="send-anyway"
              onclick={() => send(true)}>Send anyway</button
            >
          </div>
        {/if}
        <div class="composer-row">
          <button
            class="composer-to"
            type="button"
            aria-haspopup="menu"
            aria-expanded="false"
            aria-label="Recipient: {who.full}, {presence.label}. Change recipient"
            title={who.full}
            onclick={(event) => {
              void store.ensureAllAgents(row.workspaceKey);
              openMenu("to", event.currentTarget, { key, up: true });
            }}
          >
            <span class="to-label">To</span>
            <i class="dot {presence.dot}"></i>
            <span class="composer-to-name" translate="no">{who.name}</span>
            {#if who.host}<span class="host"
                ><HostTag
                  host={who.host}
                  display={to?.host_display}
                  {peers}
                /></span
              >{/if}
            <Icon name="chevD" />
          </button>
          <textarea
            bind:this={input}
            class="composer-input"
            class:is-shaking={shaking}
            name="reply"
            rows="1"
            {placeholder}
            aria-label="Reply"
            autocomplete="off"
            value={draft}
            use:durableDraft={target}
            oninput={onInput}
            onkeydown={onKeydown}
            onfocus={() => (focused = true)}
            onblur={() => (focused = false)}
            onanimationend={() => (shaking = false)}
          ></textarea>
        </div>
        <div class="composer-foot">
          <button class="text-btn" type="button" onclick={insertAt}
            ><Icon name="at" />Mention</button
          >
          <span class="composer-hint"
            ><kbd>{sendKeys}</kbd> sends and moves this thread to Waiting</span
          >
        </div>
        <button
          class="btn btn-primary composer-send"
          type="button"
          aria-label="Send"
          aria-keyshortcuts="Meta+Enter Control+Enter"
          title="Send ({sendKeys})"
          disabled={!to}
          onclick={() => send()}
        >
          <Icon name="send" /><span>Send</span>
        </button>
      </div>
    </div>
  </footer>
{/if}
