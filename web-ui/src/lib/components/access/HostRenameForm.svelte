<script>
  import { onMount, untrack } from "svelte";
  import { get } from "svelte/store";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { localWorkScope, canUseLocalWorkScope } from "$lib/localWorkScope.js";
  import {
    loadLocalWork,
    localWorkEpoch,
    saveLocalWork,
  } from "$lib/localWorkStore.js";
  import Button from "$lib/components/Button.svelte";

  /**
   * Inline rename for one machine: a friendly display name (for example
   * `build-box`) that Agents, Inbox and pickers show instead of the enrolled
   * slug. Empty restores the slug; the slug and host ID never change.
   *
   * The text is a device draft under `host:<id>:rename`, checkpointed before
   * the single network attempt and kept on failure, like the exclusion editor.
   */
  let { host, onrename = async () => {}, onclose = () => {} } = $props();

  const MAX = 120;
  const target = $derived(`host:${host.id}:rename`);
  let name = $state(
    untrack(() =>
      host.display_name && host.display_name !== host.slug
        ? host.display_name
        : "",
    ),
  );
  let ready = $state(false);
  let saving = $state(false);
  let error = $state("");
  let alive = true;
  onMount(() => () => {
    alive = false;
  });

  const trimmed = $derived(name.trim());
  const tooLong = $derived([...trimmed].length > MAX);
  const current = $derived(
    host.display_name && host.display_name !== host.slug
      ? host.display_name
      : "",
  );

  async function save(value) {
    if (saving || !ready) return;
    const scope = get(localWorkScope);
    const epoch = localWorkEpoch(scope);
    const key = target;
    const fresh = () =>
      alive && scope === get(localWorkScope) && epoch === localWorkEpoch(scope);
    saving = true;
    error = "";
    try {
      if (!canUseLocalWorkScope(scope))
        throw new Error("Sign in before saving.");
      await saveLocalWork(scope, "draft", key, { name: value }, { epoch });
      if (!fresh()) return;
      await onrename(host, value);
      const latest = await loadLocalWork(scope, "draft", key);
      if (
        !fresh() ||
        JSON.stringify(latest) !== JSON.stringify({ name: value })
      )
        return;
      await saveLocalWork(scope, "draft", key, null, { epoch });
      onclose();
    } catch {
      if (!fresh()) return;
      error =
        "The name could not be confirmed. Your text is saved if device storage is available. Check the machine's name before trying again.";
    } finally {
      saving = false;
    }
  }
</script>

<form
  class="flex flex-wrap items-start gap-2"
  data-anx-no-submit-shortcut
  data-host-rename-form={host.slug}
  use:durableForm={{
    target,
    value: { name },
    read: () => ({ name }),
    onRestore: (value) => {
      name = value?.name ?? "";
      error = "";
    },
    onReady: (value) => {
      ready = value;
    },
    checkpointClicks: false,
  }}
  onlocal-save-error={(event) => {
    error = event.detail;
  }}
  onsubmit={(event) => {
    event.preventDefault();
    if (!tooLong) void save(name);
  }}
>
  <div class="min-w-0">
    <input
      bind:value={name}
      class="w-52 rounded-md border border-edge bg-elevated px-2 py-1 text-micro text-primary"
      placeholder={host.slug}
      aria-label={`Display name for ${host.slug}`}
      autocomplete="off"
      spellcheck="false"
      maxlength={MAX + 20}
    />
    {#if tooLong}
      <p class="mt-1 text-micro text-danger-text">
        Use at most {MAX} characters.
      </p>
    {/if}
  </div>
  <Button
    type="submit"
    variant="secondary"
    size="compact"
    busy={saving}
    disabled={!ready || tooLong || trimmed === current}>Save name</Button
  >
  {#if current}
    <Button
      variant="ghost"
      size="compact"
      disabled={!ready || saving}
      onclick={() => {
        name = "";
        void save("");
      }}>Use {host.slug}</Button
    >
  {/if}
  <Button variant="ghost" size="compact" disabled={saving} onclick={onclose}
    >Cancel</Button
  >
  <p class="basis-full text-micro text-tertiary">
    Agents, Inbox and pickers show this name instead of {host.slug}. Its handles
    and host key stay the same.
  </p>
  {#if error}
    <p class="basis-full text-micro text-danger-text" role="alert">{error}</p>
  {/if}
</form>
