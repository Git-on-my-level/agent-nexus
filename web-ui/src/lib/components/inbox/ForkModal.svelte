<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { durableDraft } from "$lib/actions/durableDraft.js";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import { presenceOf } from "$lib/inboxThreadModel.js";
  import InboxModal from "./InboxModal.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Split a side topic into its own flat thread. Both threads link to each
   * other; the new one starts in Waiting on the chosen agent.
   * @type {{ onClose: () => void }}
   */
  let { onClose } = $props();

  const { store, actions } = inboxContext();

  const parent = store.selectedRow;
  const agents = $derived(parent ? store.agentsFor(parent.workspaceKey) : []);
  $effect(() => {
    if (parent?.workspaceKey) void store.ensureAllAgents(parent.workspaceKey);
  });
  const ws = parent ? store.workspace(parent.workspaceKey) : null;
  let subject = $state("");
  let body = $state("");
  let toActorId = $state(store.recipientFor(parent?.key ?? "")?.id ?? "");
  $effect(() => {
    if (!toActorId && agents[0]?.id) toActorId = agents[0].id;
  });
  let carryContext = $state(true);
  let errors = $state({});
  let sending = $state(false);
  let failure = $state("");

  async function submit() {
    errors = { subject: !subject.trim(), body: !body.trim(), to: !toActorId };
    if (Object.values(errors).some(Boolean) || !parent) return;
    sending = true;
    failure = "";
    try {
      await actions.fork(parent.key, {
        subject: subject.trim(),
        body: body.trim(),
        toActorId,
        carryContext,
      });
      onClose();
    } catch (error) {
      failure =
        error?.message ||
        "The thread could not be split off. Your text is still here.";
    } finally {
      sending = false;
    }
  }
</script>

<InboxModal
  title="Split off a thread"
  sub="Give a side topic its own thread. Both threads link to each other."
  {onClose}
>
  <form
    class="modal-body"
    id="nx-fork-form"
    data-anx-save-scope
    onsubmit={(event) => {
      event.preventDefault();
      void submit();
    }}
  >
    <div class="field">
      <span class="field-label">From</span>
      <span class="field-hint">
        {#if store.workspaces.length > 1 && ws}<i
            class="ws-dot"
            style="background: var(--ws-{ws.hue})"
          ></i>{" "}{/if}{parent?.subject}
      </span>
    </div>
    <div class="field" class:has-error={errors.subject}>
      <label for="nx-f-subj">New subject</label>
      <input
        class="input"
        class:has-error={errors.subject}
        id="nx-f-subj"
        aria-invalid={errors.subject || undefined}
        aria-describedby={errors.subject ? "nx-f-subj-err" : undefined}
        autocomplete="off"
        placeholder="e.g. Pixel 8 BLE callback crash…"
        data-autofocus
        bind:value={subject}
      />
      <span class="field-error" id="nx-f-subj-err"
        >Add a subject for the new thread.</span
      >
    </div>
    <div class="field" class:has-error={errors.to}>
      <label for="nx-f-to">To</label>
      <span class="select">
        <select
          class="input"
          id="nx-f-to"
          aria-invalid={errors.to || undefined}
          aria-describedby={errors.to ? "nx-f-to-err" : undefined}
          bind:value={toActorId}
        >
          {#each agents as a (a.id)}
            <option value={a.id}
              >{parseAgentIdentity(a).full} ({presenceOf(a).label})</option
            >
          {/each}
        </select>
        <Icon name="chevD" />
      </span>
      <span class="field-error" id="nx-f-to-err"
        >Choose who should pick this up.</span
      >
    </div>
    <label class="check">
      <input type="checkbox" bind:checked={carryContext} />
      <span>Link the latest proposal and evidence from this thread</span>
    </label>
    <div class="field" class:has-error={errors.body}>
      <label for="nx-f-msg">First message</label>
      <textarea
        class="input"
        class:has-error={errors.body}
        id="nx-f-msg"
        aria-invalid={errors.body || undefined}
        aria-describedby={errors.body ? "nx-f-msg-err" : undefined}
        autocomplete="off"
        placeholder="What should the new thread settle?…"
        bind:value={body}
        use:durableDraft={`inbox-thread:${parent?.key ?? ""}:fork`}
      ></textarea>
      <span class="field-error" id="nx-f-msg-err"
        >Write what the new thread should settle.</span
      >
    </div>
    {#if failure}<p class="field-error" style="display:block" role="alert">
        {failure}
      </p>{/if}
  </form>
  {#snippet footer()}
    <span class="field-hint"></span>
    <button class="btn" type="button" onclick={onClose}>Cancel</button>
    <button
      class="btn btn-primary"
      type="submit"
      form="nx-fork-form"
      disabled={sending}
      data-modal-submit
    >
      <Icon name="split" />{sending ? "Splitting…" : "Split off"}
    </button>
  {/snippet}
</InboxModal>
