<script>
  import { tick } from "svelte";

  import { describeGrantAuthority } from "$lib/accessGrant.js";
  import { grantDiff, orderedGrants } from "$lib/accessDirectory.js";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { GRANTS, grantInfo } from "$lib/authAdminModel.js";
  import { coreClient } from "$lib/coreClient";
  import { randomUUID } from "$lib/replayPolicy.js";
  import Button from "$lib/components/Button.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * One agent's grants, as a deliberate change rather than three bare boxes.
   *
   * Each permission carries its plain-language effect and its risk; the
   * change list says what a save adds and removes before it happens, and
   * names the agent and host it applies to, as does the save button. Adding
   * Manage agent access asks once more, naming the agent, the host and the
   * exact power.
   *
   * Saving is online-only: a permission change must never replay later from
   * a device outbox. The write carries the grants this form showed
   * (`expected_grants`), so a change someone else made in between is refused
   * (409 grants_conflict) and shown, not overwritten. The unsaved selection
   * is a device-only draft (`grants:<principal-id>`), so closing the panel or
   * reloading keeps it. A retry of the same change reuses its request key,
   * which core replays rather than applying twice.
   */
  let {
    entry,
    canEdit = false,
    saving = $bindable(false),
    onsaved = async () => {},
    onclose = () => {},
    before = undefined,
    children = undefined,
  } = $props();

  let draft = $state(null);
  let ready = $state(false);
  let restored = $state(false);
  let status = $state("idle");
  let message = $state("");
  let step = $state("edit");
  let override = $state(null);
  let storageError = $state("");
  let confirmEl = $state(null);
  /** The request key for the change in flight, reused when it is retried. */
  let attempt = null;

  let name = $derived(entry.name);
  let host = $derived(entry.hostSlug);
  let unknown = $derived(entry.grants === null && override === null);
  let current = $derived(override ?? entry.grants ?? []);
  let selected = $derived(draft ?? current);
  let diff = $derived(grantDiff(current, selected));
  let changes = $derived(diff.added.length + diff.removed.length);
  let addsAdmin = $derived(diff.added.includes("access.admin"));
  let editable = $derived(canEdit && entry.status !== "revoked" && !unknown);

  $effect(() => {
    saving = status === "saving";
  });

  /** The roster grants seen when `override` was kept; a newer read wins. */
  let overrideFrom = $state("");
  $effect(() => {
    const seen = JSON.stringify(entry.grants);
    if (override !== null && status !== "saving" && seen !== overrideFrom) {
      override = null;
    }
  });

  function same(a = [], b = []) {
    return orderedGrants(a).join(",") === orderedGrants(b).join(",");
  }

  /** Why a permission cannot be added here, or "" when it can. */
  function blockedReason(id) {
    if (current.includes(id)) return "";
    if (entry.archived)
      return "Archived agents can lose permissions, not gain them. Restore it first.";
    if (id === "access.admin" && entry.adapter)
      return `Adapters can’t hold this: every ${name} session on ${host} shares the name.`;
    return "";
  }

  function toggle(id, on) {
    const next = on
      ? orderedGrants([...selected, id])
      : selected.filter((grant) => grant !== id);
    draft = same(next, current) ? null : next;
    restored = false;
    step = "edit";
    if (status !== "saving") {
      status = "idle";
      message = "";
    }
  }

  function discard() {
    draft = null;
    restored = false;
    step = "edit";
    status = "idle";
    message = "";
  }

  function labels(ids) {
    return ids.map((id) => grantInfo(id).label).join(", ");
  }

  /** "gave X; removed Y", as a saved summary or as what someone else did. */
  function describeChange(change, who = "") {
    const parts = [];
    if (change.added.length) parts.push(`gave ${labels(change.added)}`);
    if (change.removed.length) parts.push(`removed ${labels(change.removed)}`);
    if (who) return `${who} ${parts.join(" and ")}`;
    return `Saved for ${name}: ${parts.join("; ")}.`;
  }

  function coreCode(cause) {
    const code = cause?.body?.error?.code;
    return typeof code === "string" ? code : "";
  }

  // Only these mean this exact change will never apply. A coded 5xx
  // (`internal_error`), 429, or unknown code is unconfirmed: re-read.
  const DEFINITIVE_GRANT_CODES = new Set([
    "adapter_admin_refused",
    "agent_archived",
    "human_required",
    "invalid_request",
    "not_found",
    "agent_revoked",
  ]);

  async function save(event) {
    event?.preventDefault();
    if (!editable || !ready || !changes || status === "saving") return;
    if (addsAdmin && step !== "confirm") {
      step = "confirm";
      await tick();
      confirmEl?.focus();
      return;
    }
    const grants = orderedGrants(selected);
    const expected = orderedGrants(current);
    const change = diff;
    const fingerprint = JSON.stringify([entry.id, grants, expected]);
    if (attempt?.fingerprint !== fingerprint) {
      attempt = { key: randomUUID(), fingerprint };
    }
    status = "saving";
    message = "";
    try {
      await coreClient.setPrincipalGrants(entry.id, {
        request_key: attempt.key,
        grants,
        expected_grants: expected,
      });
      attempt = null;
      draft = null;
      step = "edit";
      status = "saved";
      message = describeChange(change);
      await onsaved();
      override = null;
    } catch (cause) {
      step = "edit";
      const code = coreCode(cause);
      if (code === "grants_conflict") {
        attempt = null;
        const latest = cause?.body?.error?.details?.current_grants;
        if (Array.isArray(latest)) override = orderedGrants(latest);
        await onsaved();
        // A re-read that moved past what this panel sent is the newest word;
        // one that still shows the old grants failed, so the 409's own
        // `current_grants` stands in until a read agrees.
        const reread = entry.grants;
        const base = orderedGrants(
          reread !== null && !same(reread, expected)
            ? reread
            : (override ?? reread ?? expected),
        );
        override = reread !== null && same(reread, base) ? null : base;
        overrideFrom = JSON.stringify(reread);
        // Keep the reader's change, replayed on top of what core now holds,
        // rather than a selection that would quietly undo the other change.
        const rebased = orderedGrants([
          ...base.filter((id) => !change.removed.includes(id)),
          ...change.added,
        ]);
        draft = same(rebased, base) ? null : rebased;
        const theirs = grantDiff(expected, base);
        status = "conflict";
        message = `Someone changed ${name}’s permissions while you were editing${
          theirs.added.length || theirs.removed.length
            ? ` (${describeChange(theirs, "they")})`
            : ""
        }, so nothing was saved. Your change is kept on top of theirs; check it and save again.`;
        return;
      }
      if (DEFINITIVE_GRANT_CODES.has(code)) {
        // A definitive refusal from core: this exact change will never apply.
        attempt = null;
        status = "failed";
        message =
          code === "adapter_admin_refused"
            ? `${name} is an adapter name, so it can’t hold Manage agent access. Nothing was saved.`
            : code === "agent_archived"
              ? `${name} is archived: its permissions can be removed, not added. Nothing was saved.`
              : code === "human_required"
                ? "Only a person can change an agent’s permissions. Nothing was saved."
                : String(cause?.body?.error?.message || "Nothing was saved.");
        return;
      }
      // No answer from core: the change may or may not have landed. Read
      // again before saying which, and keep the key so a retry replays.
      status = "failed";
      message = `Couldn’t confirm the save for ${name}. Check your connection and try again; a retry can’t apply it twice.`;
      await onsaved();
      if (entry.grants !== null && same(entry.grants, grants)) {
        attempt = null;
        draft = null;
        status = "saved";
        message = describeChange(change);
      }
    }
  }
</script>

<form
  class="permissions-form"
  data-anx-save-scope
  onsubmit={save}
  onlocal-save-error={(event) => {
    storageError = `Couldn’t keep this unsaved change on this device: ${event.detail}`;
  }}
  use:durableForm={{
    target: `grants:${entry.id}`,
    value: draft,
    read: () => draft,
    onReady: (value) => {
      ready = value;
    },
    onRestore: (value, reason) => {
      draft = Array.isArray(value) && !same(value, current) ? value : null;
      restored = Boolean(draft) && !reason;
    },
  }}
>
  <div class="permissions-form__body">
    {@render before?.()}
    {#if unknown}
      <p
        class="rounded-md bg-danger-soft px-3 py-2 text-micro text-danger-text"
        role="alert"
        data-grants-unknown-panel
      >
        Couldn’t load {name}’s permissions, so they can’t be changed safely
        here. Close this panel and try again.
      </p>
    {/if}

    <fieldset
      disabled={!editable || !ready || status === "saving"}
      data-grant-options
    >
      <legend class="mb-2 text-meta font-semibold text-fg">Permissions</legend>
      <div class="grant-options">
        {#each GRANTS.slice().reverse() as grant (grant.id)}
          {@const checked = selected.includes(grant.id)}
          {@const blocked = blockedReason(grant.id)}
          <label
            class="grant-option"
            class:grant-option--on={checked}
            class:grant-option--high={grant.risk === "high"}
            data-grant-option={grant.id}
          >
            <input
              type="checkbox"
              class="grant-option__box"
              {checked}
              disabled={Boolean(blocked) && !checked}
              aria-describedby={`grant-${grant.id}-help`}
              onchange={(event) =>
                toggle(grant.id, event.currentTarget.checked)}
            />
            <span class="min-w-0 flex-1">
              <span class="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                <span class="text-meta font-medium text-fg">{grant.label}</span>
                {#if grant.risk === "high"}
                  <span
                    class="inline-flex items-center gap-1 rounded bg-warn-soft px-1.5 text-micro font-medium text-warn-text"
                    ><Icon name="shield" class="h-3 w-3" />Highest risk</span
                  >
                {:else}
                  <span
                    class="rounded border border-line px-1.5 text-micro text-fg-muted"
                    >Moderate risk</span
                  >
                {/if}
                {#if diff.added.includes(grant.id)}
                  <span class="text-micro font-medium text-ok-text">Adding</span
                  >
                {:else if diff.removed.includes(grant.id)}
                  <span class="text-micro font-medium text-danger-text"
                    >Removing</span
                  >
                {/if}
              </span>
              <span
                id={`grant-${grant.id}-help`}
                class="mt-0.5 block text-micro text-fg-muted"
              >
                <span class:text-warn-text={grant.risk === "high"}
                  >{grant.description}</span
                >
                {#if blocked}<span class="block">{blocked}</span>{/if}
              </span>
            </span>
          </label>
        {/each}
      </div>
    </fieldset>

    <section
      class="permissions-diff"
      aria-labelledby="permissions-diff-title"
      data-grant-diff
    >
      <h3 id="permissions-diff-title" class="text-micro font-semibold text-fg">
        Changes for {name}{host ? ` on ${host}` : ""}
      </h3>
      {#if changes}
        <ul class="mt-1.5 space-y-1 text-meta">
          {#each diff.added as id (id)}
            <li class="flex gap-2 text-fg" data-diff-added={id}>
              <span class="w-3 font-semibold text-ok-text" aria-hidden="true"
                >+</span
              ><span
                ><span class="sr-only">Adds </span>{grantInfo(id).label}</span
              >
            </li>
          {/each}
          {#each diff.removed as id (id)}
            <li class="flex gap-2 text-fg" data-diff-removed={id}>
              <span
                class="w-3 font-semibold text-danger-text"
                aria-hidden="true">−</span
              ><span
                ><span class="sr-only">Removes </span>{grantInfo(id)
                  .label}</span
              >
            </li>
          {/each}
        </ul>
        {#if restored}
          <p class="mt-1.5 text-micro text-fg-muted" data-draft-restored>
            Unsaved from earlier on this device.
          </p>
        {/if}
      {:else}
        <p class="mt-1 text-micro text-fg-muted">
          No changes. {current.length
            ? `${name} holds ${labels(current)}.`
            : `${name} holds no permissions.`}
        </p>
      {/if}
    </section>

    {#if storageError}
      <p class="text-micro text-danger-text" role="alert">{storageError}</p>
    {/if}
    {@render children?.()}
  </div>

  <footer class="permissions-form__footer">
    {#if step === "confirm"}
      <div
        class="admin-confirm"
        role="group"
        aria-labelledby="admin-confirm-title"
        tabindex="-1"
        bind:this={confirmEl}
        data-admin-confirm
      >
        <p id="admin-confirm-title" class="text-meta font-semibold text-fg">
          Give {name}{host ? ` on ${host}` : ""} Manage agent access?
        </p>
        <p class="mt-1 text-micro text-fg-muted">
          {describeGrantAuthority({
            who: `${name} on ${host}`,
            grants: ["access.admin"],
            hostSlug: host,
          })}
        </p>
        <div class="mt-3 flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onclick={() => (step = "edit")}>Back</Button>
          <Button
            type="submit"
            variant="primary"
            busy={status === "saving"}
            class="admin-confirm__go"
            >{status === "saving"
              ? "Saving…"
              : `Give ${name} Manage agent access`}</Button
          >
        </div>
      </div>
    {:else}
      <p
        class="min-w-0 flex-1 text-micro"
        class:text-ok-text={status === "saved"}
        class:text-danger-text={status === "failed" || status === "conflict"}
        class:text-fg-muted={status === "idle" || status === "saving"}
        role="status"
        data-save-state={status}
      >
        {#if status === "saving"}Saving…{:else if message}{message}{:else if !canEdit}Only
          a person can change an agent’s permissions.{:else if changes}{changes ===
          1
            ? "1 unsaved change"
            : `${changes} unsaved changes`}{/if}
      </p>
      <div class="flex shrink-0 flex-wrap justify-end gap-2">
        {#if changes && editable}
          <Button
            variant="ghost"
            disabled={status === "saving"}
            onclick={discard}>Discard</Button
          >
        {/if}
        {#if editable}
          <Button
            type="submit"
            variant="primary"
            busy={status === "saving"}
            disabled={!ready || !changes}
            saveShortcut
            aria-keyshortcuts="Meta+S Control+S"
            class="max-w-[16rem]"
            ><span class="truncate"
              >{status === "saving"
                ? "Saving…"
                : status === "failed" && changes
                  ? "Try again"
                  : `Save for ${name}`}</span
            ></Button
          >
        {:else}
          <Button variant="secondary" onclick={onclose}>Close</Button>
        {/if}
      </div>
    {/if}
  </footer>
</form>

<style>
  .permissions-form {
    display: flex;
    min-height: 0;
    flex: 1;
    flex-direction: column;
  }
  .permissions-form__body {
    display: flex;
    min-height: 0;
    flex: 1;
    flex-direction: column;
    gap: 1rem;
    padding: 1rem 1.25rem 1.25rem;
    overflow-y: auto;
  }
  .grant-options {
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--radius-md);
  }
  .grant-option {
    display: flex;
    gap: 0.75rem;
    min-height: 2.75rem;
    padding: 0.75rem;
    border-top: 1px solid var(--line-subtle);
    cursor: pointer;
    transition: background-color var(--motion-fast);
  }
  .grant-option:first-child {
    border-top: 0;
  }
  .grant-option:hover {
    background: var(--panel-hover);
  }
  .grant-option--on {
    background: color-mix(in srgb, var(--accent) 6%, transparent);
  }
  .grant-option--high.grant-option--on {
    background: color-mix(in srgb, var(--warn) 8%, transparent);
  }
  fieldset:disabled .grant-option,
  .grant-option:has(input:disabled) {
    cursor: not-allowed;
  }
  .grant-option__box {
    width: 1rem;
    height: 1rem;
    flex: none;
    margin-top: 0.125rem;
    accent-color: var(--accent-solid);
  }
  .permissions-diff {
    padding: 0.75rem;
    border: 1px dashed var(--line-strong);
    border-radius: var(--radius-md);
  }
  .permissions-form__footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
    padding: 0.875rem 1.25rem calc(0.875rem + env(safe-area-inset-bottom, 0px));
    border-top: 1px solid var(--line);
    background: var(--panel);
  }
  .admin-confirm {
    width: 100%;
    padding: 0.75rem;
    border-radius: var(--radius-md);
    background: var(--warn-soft);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--warn) 45%, transparent);
  }
  .admin-confirm:focus {
    outline: none;
  }
  .admin-confirm:focus-visible {
    outline: 2px solid var(--accent);
  }
  .permissions-form :global(.admin-confirm__go) {
    background: color-mix(in srgb, var(--warn) 62%, #1a1206);
  }
  .permissions-form :global(.admin-confirm__go:hover) {
    background: color-mix(in srgb, var(--warn) 74%, #1a1206);
  }
</style>
