<script>
  import { GRANTS, principalGrants } from "$lib/authAdminModel.js";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { coreClient } from "$lib/coreClient";
  import { accessErrorMessage } from "$lib/accessErrors.js";
  import { randomUUID } from "$lib/replayPolicy.js";

  /**
   * One agent's grants. Saving is online-only: a permission change must never
   * replay later from a device outbox. The write carries the grants this page
   * read (`expected_grants`), so a change someone else made in between is
   * refused rather than overwritten. The unsaved selection is kept as a
   * device-only draft so a reload does not lose it.
   */
  let {
    principal,
    canEdit = false,
    adapter = false,
    onchanged = async () => {},
  } = $props();
  let draft = $state(null);
  let ready = $state(false);
  let status = $state("idle");
  let error = $state("");
  let current = $derived(principalGrants(principal));
  let selected = $derived(draft ?? current);
  let target = $derived(`grants:${principal.agent_id}`);

  async function save(event) {
    event.preventDefault();
    if (draft === null || status === "saving") return;
    const grants = [...selected];
    status = "saving";
    error = "";
    try {
      await coreClient.setPrincipalGrants(principal.agent_id, {
        request_key: randomUUID(),
        grants,
        expected_grants: current,
      });
      draft = null;
      status = "saved";
      await onchanged();
    } catch (cause) {
      status = "failed";
      error =
        cause?.code === "grants_conflict" || cause?.status === 409
          ? "These permissions changed since you opened the page. The current ones are shown; check them and save again."
          : accessErrorMessage(cause, "The permissions were not saved.");
      if (cause?.status === 409) await onchanged();
    }
  }
</script>

<details class="mt-1 pl-5 text-micro text-fg-muted">
  <summary class="cursor-pointer">Permissions</summary>
  {#if canEdit}
    <p class="my-2">
      Any process with this host’s key can use these permissions by claiming
      this agent’s name.
    </p>
    <form
      class="space-y-2"
      data-anx-save-scope
      onsubmit={save}
      onlocal-save-error={() => {
        error = "Couldn’t keep this unsaved change on this device.";
      }}
      use:durableForm={{
        target,
        value: draft,
        read: () => draft,
        onReady: (value) => {
          ready = value;
        },
        onRestore: (value) => {
          draft = value;
        },
      }}
    >
      <fieldset class="space-y-1" disabled={!ready || status === "saving"}>
        <legend class="sr-only">Agent permissions</legend>
        {#each GRANTS as grant (grant.id)}
          {@const blocked =
            adapter &&
            grant.id === "access.admin" &&
            !current.includes(grant.id)}
          <label class="flex items-center gap-2">
            <input
              type="checkbox"
              checked={selected.includes(grant.id)}
              disabled={blocked}
              onchange={(event) => {
                status = "idle";
                draft = event.currentTarget.checked
                  ? [...selected, grant.id]
                  : selected.filter((value) => value !== grant.id);
              }}
            />
            {grant.label}
            {#if blocked}<span class="text-fg-subtle"
                >(not for adapter names)</span
              >{/if}
          </label>
        {/each}
      </fieldset>
      <button
        type="submit"
        class="ui-btn-secondary"
        data-anx-save-shortcut
        disabled={!ready || draft === null || status === "saving"}
        >{status === "saving" ? "Saving…" : "Save permissions"}</button
      >
    </form>
    <p role="status" class="min-h-4">
      {#if status === "saved"}Saved.{/if}
    </p>
    {#if error}<p role="alert" class="text-danger-text">{error}</p>{/if}
  {:else}
    <p>
      {current
        .map(
          (grant) => GRANTS.find((entry) => entry.id === grant)?.label ?? grant,
        )
        .join(", ") || "No additional permissions"}
    </p>
  {/if}
</details>
