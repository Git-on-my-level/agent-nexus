<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { durableDraft } from "$lib/actions/durableDraft.js";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import { compactHostLabels, parseAgentIdentity } from "$lib/agentIdentity.js";
  import { presenceOf } from "$lib/inboxThreadModel.js";
  import InboxModal from "./InboxModal.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * New thread. In the unified inbox the reader picks a workspace first; the
   * `To:` agent pre-fills from that workspace's default recipient and is
   * required when there is none.
   * @type {{ onClose: () => void }}
   */
  let { onClose } = $props();

  const { store, actions, openMenu } = inboxContext();

  const multi = store.workspaces.length > 1;
  const saved = store.drafts.__compose ?? {};
  let workspaceKey = $state(
    saved.workspaceKey ??
      (multi
        ? store.scope === "all"
          ? ""
          : store.scope
        : (store.workspaces[0]?.key ?? "")),
  );
  let toActorId = $state(saved.toActorId ?? "");
  let subjectRef = $state(saved.subjectRef ?? "");
  let subject = $state(saved.subject ?? "");
  let body = $state(saved.body ?? "");
  let errors = $state({});
  let sending = $state(false);
  let failure = $state("");

  const agents = $derived(workspaceKey ? store.agentsFor(workspaceKey) : []);
  const fallback = $derived(
    workspaceKey ? store.defaultRecipient(workspaceKey) : "",
  );
  const wsLabel = $derived(store.workspace(workspaceKey)?.label ?? "");
  const chosen = $derived(agents.find((a) => a.id === toActorId) ?? null);
  const peers = $derived(compactHostLabels(agents));
  const chosenId = $derived(chosen ? parseAgentIdentity(chosen) : null);
  const fallbackName = $derived(
    parseAgentIdentity(agents.find((a) => a.id === fallback) ?? {}).name,
  );

  function openPicker(event) {
    if (!workspaceKey) return;
    void store.ensureAllAgents(workspaceKey);
    openMenu("compose-to", event.currentTarget, {
      workspaceKey,
      selectedId: toActorId,
      onPick: (id) => {
        toActorId = id;
        errors = { ...errors, to: false };
      },
    });
  }
  const initiatives = $derived(
    [
      ...new Map(
        store.rows
          .filter((r) => r.workspaceKey === workspaceKey && r.subject_item?.ref)
          .map((r) => [
            r.subject_item.ref,
            r.subject_item.title || r.subject_item.ref,
          ]),
      ),
    ].map(([ref, title]) => ({ ref, title })),
  );

  $effect(() => {
    if (workspaceKey) void store.ensureAllAgents(workspaceKey);
  });

  $effect(() => {
    if (!toActorId && fallback && agents.some((a) => a.id === fallback))
      toActorId = fallback;
  });

  $effect(() => {
    store.drafts.__compose = {
      workspaceKey,
      toActorId,
      subjectRef,
      subject,
      body,
    };
  });

  async function submit() {
    const next = {
      workspace: multi && !workspaceKey,
      to: !toActorId,
      subject: !subject.trim(),
      body: !body.trim(),
    };
    errors = next;
    if (Object.values(next).some(Boolean)) return;
    sending = true;
    failure = "";
    try {
      await actions.compose({
        workspaceKey,
        toActorId,
        subjectRef,
        subject: subject.trim(),
        body: body.trim(),
      });
      delete store.drafts.__compose;
      body = "";
      onClose();
    } catch (error) {
      failure =
        error?.message ||
        "The thread could not be started. Your text is still here.";
    } finally {
      sending = false;
    }
  }
</script>

<InboxModal
  title="New thread"
  sub="One topic or decision per thread. Agents get your message as written."
  {onClose}
>
  <form
    class="modal-body"
    id="nx-compose-form"
    data-anx-save-scope
    onsubmit={(event) => {
      event.preventDefault();
      void submit();
    }}
  >
    <div class="field-row">
      {#if multi}
        <div class="field" class:has-error={errors.workspace}>
          <label for="nx-c-ws">Workspace</label>
          <span class="select">
            <select
              class="input"
              id="nx-c-ws"
              aria-invalid={errors.workspace || undefined}
              aria-describedby={errors.workspace ? "nx-c-ws-err" : undefined}
              bind:value={workspaceKey}
              onchange={() => (
                (toActorId = ""),
                (errors = { ...errors, workspace: false })
              )}
            >
              <option value="">Choose a workspace…</option>
              {#each store.workspaces as ws (ws.key)}<option value={ws.key}
                  >{ws.label}</option
                >{/each}
            </select>
            <Icon name="chevD" />
          </span>
          <span class="field-error" id="nx-c-ws-err"
            >Choose where this thread lives.</span
          >
        </div>
      {/if}
      <div class="field" class:has-error={errors.to}>
        <label for="nx-c-to">To</label>
        <button
          class="input picker-field"
          class:has-error={errors.to}
          id="nx-c-to"
          aria-describedby={errors.to ? "nx-c-to-err" : undefined}
          type="button"
          aria-haspopup="menu"
          aria-expanded="false"
          disabled={!workspaceKey}
          title={chosenId?.full}
          onclick={openPicker}
        >
          {#if chosen && chosenId}
            <i class="dot {presenceOf(chosen).dot}" aria-hidden="true"></i>
            <span class="picker-name" translate="no">{chosenId.name}</span>
            {#if chosenId.host}<HostTag
                host={chosenId.host}
                display={chosen.host_display}
                {peers}
              />{/if}
          {:else}
            <span class="placeholder"
              >{workspaceKey
                ? "Choose an agent…"
                : "Pick a workspace first"}</span
            >
          {/if}
          <Icon name="chevD" />
        </button>
        <span class="field-error" id="nx-c-to-err">
          {fallback
            ? "Choose who should pick this up."
            : `${wsLabel || "This workspace"} has no default recipient. Choose who should pick this up.`}
        </span>
        {#if workspaceKey}
          <span class="field-hint">
            {fallback
              ? `${fallbackName} is the default${multi ? ` for ${wsLabel}` : ""}.`
              : "No default recipient is set, so choose one."}
          </span>
        {/if}
      </div>
    </div>
    {#if initiatives.length}
      <div class="field">
        <label for="nx-c-ref"
          >Initiative <span class="field-hint">(optional)</span></label
        >
        <span class="select">
          <select class="input" id="nx-c-ref" bind:value={subjectRef}>
            <option value="">None</option>
            {#each initiatives as i (i.ref)}<option value={i.ref}
                >{i.title}</option
              >{/each}
          </select>
          <Icon name="chevD" />
        </span>
      </div>
    {/if}
    <div class="field" class:has-error={errors.subject}>
      <label for="nx-c-subj">Subject</label>
      <input
        class="input"
        class:has-error={errors.subject}
        id="nx-c-subj"
        aria-invalid={errors.subject || undefined}
        aria-describedby={errors.subject ? "nx-c-subj-err" : undefined}
        autocomplete="off"
        placeholder="e.g. Pixel 8 BLE callback crash…"
        data-autofocus
        bind:value={subject}
      />
      <span class="field-error" id="nx-c-subj-err"
        >Add a subject so the thread is easy to find.</span
      >
    </div>
    <div class="field" class:has-error={errors.body}>
      <label for="nx-c-msg">Message</label>
      <textarea
        class="input"
        class:has-error={errors.body}
        id="nx-c-msg"
        aria-invalid={errors.body || undefined}
        aria-describedby={errors.body ? "nx-c-msg-err" : undefined}
        autocomplete="off"
        placeholder="What do you need? Mention an agent with @ to loop them in…"
        bind:value={body}
        use:durableDraft={"inbox-thread:compose:body"}
      ></textarea>
      <span class="field-error" id="nx-c-msg-err"
        >Write what you need before sending.</span
      >
    </div>
    {#if failure}<p class="field-error" style="display:block" role="alert">
        {failure}
      </p>{/if}
  </form>
  {#snippet footer()}
    <span class="field-hint">Sending moves it to Waiting.</span>
    <button class="btn" type="button" onclick={onClose}>Cancel</button>
    <button
      class="btn btn-primary"
      type="submit"
      form="nx-compose-form"
      disabled={sending}
      data-anx-save-shortcut
      data-modal-submit
    >
      <Icon name="send" />{sending ? "Sending…" : "Send"}
    </button>
  {/snippet}
</InboxModal>
