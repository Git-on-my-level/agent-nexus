<script>
  import { grantLabels, principalGrants } from "$lib/authAdminModel.js";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { enqueueLocalMutation } from "$lib/mutationOutbox.js";
  import { randomUUID } from "$lib/replayPolicy.js";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";

  let { principal, canEdit = false, onchanged = async () => {} } = $props();
  let draft = $state(null);
  let ready = $state(false);
  let error = $state("");
  let current = $derived(principalGrants(principal));
  let selected = $derived(draft ?? current);
  let target = $derived(`grants:${principal.agent_id}`);

  async function save(event) {
    event.preventDefault();
    const key = randomUUID();
    const grants = [...selected];
    try {
      await enqueueLocalMutation({
        operation: "auth.grants.set",
        key,
        target,
        title: "Update agent permissions",
        draft: grants,
        request: { id: principal.agent_id, body: { request_key: key, grants } },
      });
      error = "";
    } catch {
      error = "Couldn’t save the permissions change on this device.";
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
      onsubmit={save}
      onlocal-save-error={() => {
        error = "Couldn’t save this change on this device.";
      }}
      use:durableForm={{
        target,
        value: draft,
        read: () => draft,
        onReady: (value) => {
          ready = value;
        },
        onRestore: (value, reason, receipt) => {
          draft =
            reason === "confirmed" ? (receipt.result?.grants ?? null) : value;
          if (reason === "confirmed") void onchanged();
        },
      }}
    >
      <fieldset class="space-y-1" disabled={!ready}>
        <legend class="sr-only">Agent permissions</legend>
        {#each Object.entries(grantLabels) as [grant, label] (grant)}
          <label class="flex items-center gap-2">
            <input
              type="checkbox"
              checked={selected.includes(grant)}
              onchange={(event) => {
                draft = event.currentTarget.checked
                  ? [...selected, grant]
                  : selected.filter((value) => value !== grant);
              }}
            />
            {label}
          </label>
        {/each}
      </fieldset>
      <button
        type="submit"
        class="ui-btn-secondary"
        disabled={!ready || draft === null}>Save permissions</button
      >
    </form>
    {#if error}<p role="alert" class="text-danger-text">{error}</p>{/if}
    <MutationSendStatus {target} />
  {:else}
    <p>
      {current
        .map((grant) => grantLabels[grant])
        .filter(Boolean)
        .join(", ") || "No additional permissions"}
    </p>
  {/if}
</details>
