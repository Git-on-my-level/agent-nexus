<script>
  import { fromAction } from "svelte/attachments";
  import { tick, untrack } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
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
    openProposal,
    nameClashes,
    presenceOf,
    stampTime,
  } from "$lib/inboxThreadModel.js";
  import { repeatsLastReply } from "$lib/inboxRepeatReply.js";
  import { deskReplyMode } from "$lib/inboxDestination.js";
  import { RETURN_AFTER_OPTIONS } from "$lib/inboxFollowUp.js";
  import {
    isNoteMode,
    returnAfter,
    setNoteMode,
    setReturnAfter,
  } from "$lib/composerMode.svelte.js";
  import { isDeskWorkspace } from "$lib/inboxSources.js";
  import { decisionOptions } from "$lib/inboxDecisionModel.js";
  import { formatShortcut } from "$lib/keyboardHints.js";
  import {
    destinationSummary,
    ownerChangeDecision,
    recallOwner,
    rememberOwner,
    rerouteGuardCopy,
  } from "$lib/inboxComposerGuard.js";
  import { inboxContext } from "./inboxContext.js";
  import RecipientNotice from "./RecipientNotice.svelte";
  import { overrideId, pinnedOverride } from "$lib/inboxRecipientFallback.js";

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

  const { durableDraft, store, actions, openMenu, closeMenu, ui, ownerOnly } =
    inboxContext();

  const isOwnerOnly = $derived(
    Boolean(ownerOnly || isDeskWorkspace(store, row.workspaceKey)),
  );
  const proposalHasOptions = $derived(
    decisionOptions(openProposal(store.detail?.entries)).length > 0,
  );
  const answering = $derived(isOwnerOnly && hasProposal && !proposalHasOptions);
  const key = $derived(row.key);
  // On a Desk ask with options: does the agent read replies (`follow_up`),
  // or only the final decision (`record`)?
  const replyMode = $derived(
    isOwnerOnly && hasProposal && proposalHasOptions
      ? deskReplyMode(row, store.details[row.key]?.detail?.entries)
      : "",
  );
  const followUp = $derived(replyMode === "follow_up");
  const recordOnly = $derived(replyMode === "record");
  const noting = $derived(followUp && isNoteMode(key));
  const sendLabel = $derived(
    answering
      ? "Answer"
      : noting
        ? "Save note"
        : followUp
          ? "Follow up"
          : recordOnly
            ? "Save reply"
            : "Send",
  );
  const hint = $derived(
    answering
      ? "sends your answer and moves this thread to Done"
      : noting
        ? "saves a note without waking the agent"
        : followUp
          ? "sends and moves this thread to Waiting"
          : recordOnly
            ? "saves your reply and keeps the ask open in Inbox"
            : isOwnerOnly
              ? "sends your reply"
              : "sends and moves this thread to Waiting",
  );
  const draft = $derived(store.drafts[key] ?? "");
  const to = $derived(store.recipientFor(key));
  const presence = $derived(presenceOf(to));
  const who = $derived(parseAgentIdentity(to ?? {}));
  const offline = $derived(to?.wake_state === "offline");
  // Seen recently but nothing can wake it: replies wait for its check-in.
  const checkIn = $derived(to?.wake_state === "answer_only");
  $effect(() => {
    if (!isOwnerOnly && (offline || checkIn) && row.workspaceKey)
      void store.ensureAllAgents(row.workspaceKey);
  });
  const agents = $derived(store.agentsFor(row.workspaceKey));
  // Warm the picker roster once the composer is idle, so opening `To` or
  // typing `@` never waits on the first page of agents.
  $effect(() => {
    const workspaceKey = row.workspaceKey;
    if (isOwnerOnly || !workspaceKey) return;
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
    !isOwnerOnly && (offline || checkIn)
      ? agents.find((a) => a.wake_state === "online" && a.id !== to?.id)
      : null,
  );

  // The destination stays in view beside Send while typing: workspace (when
  // several are shown), the recipient and its host.
  const showWs = $derived(store.workspaces.length > 1);
  const dest = $derived(
    destinationSummary(to, {
      workspace: showWs ? (store.workspace(row.workspaceKey)?.label ?? "") : "",
    }),
  );

  // Never switch who gets a half-written reply behind the reader's back: an
  // owner change from elsewhere while a draft is in the box pins `To:` to
  // the previous recipient and asks. The draft is never touched.
  const recalled = untrack(() =>
    recallOwner(store, key, row.owner_agent?.id ?? "", to),
  );
  // Bookkeeping only (read inside untrack), so a plain object, not state.
  const seen = { owner: recalled.owner, recipient: recalled.recipient };
  let reroute = $state(null);
  $effect(() => {
    // The committed owner, from the same store read as `to`, so both move
    // together. A reroute in flight is a transition patch on the row; its
    // confirmation lands while that patch is still present (`userInitiated`).
    if (isOwnerOnly) return;
    const owner = store.rowByKey(key)?.owner_agent ?? row.owner_agent ?? null;
    const current = to;
    untrack(() => {
      const ownerId = owner?.id ?? "";
      const decision = ownerChangeDecision({
        ackedOwnerId: seen.owner,
        ownerId,
        draft,
        overrideId: overrideId(store.toOverride[key]),
        userInitiated:
          store.transitions[key]?.patch?.owner_agent?.id === ownerId,
        previousRecipientId: seen.recipient?.id ?? "",
      });
      if (decision === "guard" && seen.recipient) {
        const from = seen.recipient;
        // Pin the whole descriptor, not just an id: a roster page that does
        // not list `from` must never let the reply fall through to the owner.
        store.toOverride = { ...store.toOverride, [key]: pinnedOverride(from) };
        reroute = { from, to: owner, copy: rerouteGuardCopy(from, owner) };
      } else if (decision === "ack" && reroute) reroute = null;
      if (decision !== "none") seen.owner = ownerId;
      if (decision !== "guard") seen.recipient = current;
      rememberOwner(store, key, seen.owner, seen.recipient);
    });
  });
  // An explicit `To:` choice settles the question.
  $effect(() => {
    const override = overrideId(store.toOverride[key]);
    untrack(() => {
      if (reroute && override !== reroute.from.id) reroute = null;
    });
  });

  function keepPrevious() {
    reroute = null;
    input?.focus();
  }

  function switchToOwner() {
    const next = { ...store.toOverride };
    delete next[key];
    store.toOverride = next;
    reroute = null;
    input?.focus();
  }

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
    answering
      ? "Answer this ask…"
      : noting
        ? "Write a note. It won’t wake the agent…"
      : wakeFailed
        ? `Add more for ${who.name}… (your reply is saved)`
        : hasProposal && (isOwnerOnly || !ui.mobile)
          ? "Reply, or add a note to your choice…"
          : `Reply to ${who.name}…`,
  );
  // A draft that repeats the reply already in the thread (a restored copy,
  // or a retype after a failed wake) needs an explicit "Send anyway".
  const repeat = $derived(
    noting
      ? null
      : repeatsLastReply(draft, store.details[key]?.detail?.entries),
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
    if (isOwnerOnly) return;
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
    if (noting) void actions.note(key, text);
    else
      void actions.reply(
        key,
        text,
        followUp ? { returnAfterSeconds: returnAfter(key) } : undefined,
      );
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
        class={["jump-chip", { "is-visible": !decisionVisible }]}
        type="button"
        tabindex={decisionVisible ? -1 : 0}
        onclick={onJump}
      >
        <Icon name="arrowD" /><span>Jump to the decision</span>
      </button>
    {/if}
    <div class="reading-col">
      <div
        class={[
          "composer",
          {
            "is-open": open,
            "is-note": noting,
            "has-long-send": noting || followUp || recordOnly,
          },
        ]}
        bind:this={box}
      >
        {#if reroute}
          <div
            class="composer-notice composer-reroute"
            role="alert"
            data-reroute-guard
          >
            <Icon name="handoff" />
            <p>{reroute.copy.text}</p>
            <button
              class="btn btn-sm"
              type="button"
              data-action="keep-recipient"
              onclick={keepPrevious}>{reroute.copy.keep}</button
            >
            <button
              class="btn btn-sm"
              type="button"
              data-action="switch-recipient"
              onclick={switchToOwner}>{reroute.copy.switchTo}</button
            >
          </div>
        {/if}
        {#if !isOwnerOnly}<RecipientNotice
            rowKey={key}
            workspaceKey={row.workspaceKey}
          />{/if}
        {#if recordOnly}
          <div class="composer-notice" role="note" data-reply-notice>
            <Icon name="info" />
            <p>
              This integration only reads final decisions — replies stay as
              notes in Inbox.
            </p>
          </div>
        {:else if followUp}
          <div class="composer-modes" data-reply-modes>
            <div class="composer-mode" role="group" aria-label="Send as">
              <button
                type="button"
                aria-pressed={!noting}
                title="Asks the agent and moves this thread to Waiting"
                onclick={() => setNoteMode(key, false)}>Follow-up</button
              >
              <button
                type="button"
                aria-pressed={noting}
                title="Stays on the thread. The agent is not woken."
                onclick={() => setNoteMode(key, true)}>Note</button
              >
            </div>
            {#if noting}
              <span class="composer-modes-text"
                >Stays on this thread. The agent isn’t woken.</span
              >
            {:else}
              <label class="composer-return">
                <span>Return if no reply in</span>
                <select
                  value={returnAfter(key)}
                  onchange={(event) =>
                    setReturnAfter(key, Number(event.currentTarget.value))}
                >
                  {#each RETURN_AFTER_OPTIONS as o (o.seconds)}
                    <option value={o.seconds}>{o.label}</option>
                  {/each}
                </select>
              </label>
            {/if}
          </div>
        {/if}
        {#if checkIn && isOwnerOnly && !recordOnly && !noting}
          <div class="composer-notice" role="status">
            <Icon name="clock" />
            <p>
              <b translate="no">{whoLabel}</b> can read your {answering
                ? "answer"
                : "reply"} at its next check-in.
            </p>
          </div>
        {:else if checkIn && !isOwnerOnly}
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
            disabled={isOwnerOnly}
            aria-haspopup={isOwnerOnly ? undefined : "menu"}
            aria-expanded="false"
            aria-label="Recipient: {who.full}, {presence.label}{isOwnerOnly
              ? ''
              : '. Change recipient'}"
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
            {#if !isOwnerOnly}<Icon name="chevD" />{/if}
          </button>
          <textarea
            bind:this={input}
            class={["composer-input", { "is-shaking": shaking }]}
            name="reply"
            rows="1"
            {placeholder}
            aria-label={answering ? "Answer" : noting ? "Note" : "Reply"}
            autocomplete="off"
            value={draft}
            {@attach fromAction(durableDraft, () => target)}
            oninput={onInput}
            onkeydown={onKeydown}
            onfocus={() => (focused = true)}
            onblur={() => (focused = false)}
            onanimationend={() => (shaking = false)}
          ></textarea>
        </div>
        <div class="composer-foot">
          {#if !isOwnerOnly}<button
              class="text-btn"
              type="button"
              onclick={insertAt}><Icon name="at" />Mention</button
            >{/if}
          <span class="composer-hint"
            ><kbd>{sendKeys}</kbd>
            {hint}</span
          >
        </div>
        {#if dest.label}
          <span class="composer-dest" title={dest.title} data-composer-dest>
            <Icon name="send" />
            {#each dest.parts as part, i (part.kind)}
              {#if i}<span class="sep" aria-hidden="true">·</span>{/if}
              <span class="dest-{part.kind}" translate="no">{part.text}</span>
            {/each}
          </span>
        {/if}
        <button
          class="btn btn-primary composer-send"
          type="button"
          aria-label={sendLabel}
          aria-keyshortcuts="Meta+Enter Control+Enter"
          title="{sendLabel} ({sendKeys})"
          disabled={!to}
          onclick={() => send()}
        >
          <Icon name="send" /><span>{sendLabel}</span>
        </button>
      </div>
    </div>
  </footer>
{/if}
