<script>
  import { onMount } from "svelte";
  import { get } from "svelte/store";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession";
  import Button from "$lib/components/Button.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import InlineAlert from "$lib/components/InlineAlert.svelte";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { coreClient } from "$lib/coreClient";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import { localWorkEpoch, saveLocalWork } from "$lib/localWorkStore.js";
  import { mutationOutbox } from "$lib/mutationOutbox.js";
  import {
    NOTIFICATION_SETTINGS_OPERATION,
    NOTIFICATION_SETTINGS_TARGET as target,
    addressLabel,
    channelLabel,
    draftDirty,
    draftFromSettings,
    enqueueNotificationSettings,
    isPrincipalRow,
    reconcileDraft,
    rowEnabled,
    setRowEnabled,
    validateDraft,
  } from "$lib/notificationSettings.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import SettingsLayout from "$lib/components/page/SettingsLayout.svelte";

  let settings = $state(null);
  let draft = $state(null);
  let draftReady = $state(false);
  let loading = $state(true);
  let loadError = $state("");
  let saveError = $state("");
  let notice = $state("");
  let preparing = $state(false);
  let alive = true;
  let ticket = 0;

  const isHuman = $derived(isHumanWorkspacePrincipal($authenticatedAgent));
  const pending = $derived(
    $mutationOutbox.find((entry) => entry.target === target),
  );
  const problems = $derived(validateDraft(draft));
  const dirty = $derived(
    Boolean(draft && settings) && draftDirty(draft, settings),
  );
  const available = $derived(settings?.available_channels ?? []);

  /** A link on this site opens in place; anywhere else, in a new tab. */
  const sameOrigin = (href) => {
    try {
      return new URL(href).origin === window.location.origin;
    } catch {
      return false;
    }
  };

  const snapshot = () => (draft ? JSON.parse(JSON.stringify(draft)) : null);

  function restore(value, reason = "") {
    if (reason === "privacy") {
      draft = settings ? draftFromSettings(settings) : null;
      notice = "";
      return;
    }
    // A draft can restore before the canonical list arrives; load() reconciles.
    draft = value && settings ? reconcileDraft(value, settings) : value;
  }

  async function load() {
    const mine = ++ticket;
    const scope = get(localWorkScope);
    const epoch = localWorkEpoch(scope);
    loading = true;
    loadError = "";
    try {
      const result = await coreClient.getNotificationSettings();
      if (
        !alive ||
        mine !== ticket ||
        scope !== get(localWorkScope) ||
        epoch !== localWorkEpoch(scope)
      )
        return;
      settings = result;
      draft = draft ? reconcileDraft(draft, result) : draftFromSettings(result);
    } catch {
      if (mine === ticket)
        loadError =
          "Notification settings could not be loaded. Try again in a moment.";
    } finally {
      if (mine === ticket) loading = false;
    }
  }

  $effect(() => {
    if (!isHuman) {
      loading = false;
      return;
    }
    if (draftReady) void load();
  });

  async function save() {
    if (!draft || pending || preparing || !dirty) return;
    preparing = true;
    saveError = "";
    notice = "";
    const scope = get(localWorkScope);
    const epoch = localWorkEpoch(scope);
    try {
      const value = snapshot();
      await saveLocalWork(scope, "draft", target, value, { epoch });
      if (scope !== get(localWorkScope) || epoch !== localWorkEpoch(scope))
        return;
      await enqueueNotificationSettings(value, {
        href: window.location.pathname,
      });
    } catch (error) {
      saveError =
        error?.message ||
        "Your choices are saved on this device. Copy them before closing this tab.";
    } finally {
      preparing = false;
    }
  }

  async function discard() {
    if (pending || preparing || !settings) return;
    const scope = get(localWorkScope);
    const epoch = localWorkEpoch(scope);
    const previous = snapshot();
    draft = draftFromSettings(settings);
    saveError = "";
    try {
      await saveLocalWork(scope, "draft", target, null, { epoch });
    } catch {
      if (scope !== get(localWorkScope) || epoch !== localWorkEpoch(scope))
        return;
      draft = previous;
      saveError =
        "The saved draft could not be discarded. Your choices are still here.";
    }
  }

  onMount(() => {
    const confirmed = (event) => {
      if (
        event.detail?.scope !== get(localWorkScope) ||
        event.detail.operation !== NOTIFICATION_SETTINGS_OPERATION
      )
        return;
      const result = event.detail.result;
      if (!Array.isArray(result?.channels)) return;
      settings = result;
      // Keep newer typing; only follow the server when nothing changed since.
      if (
        !draft ||
        JSON.stringify(draft) === JSON.stringify(event.detail.draft)
      )
        draft = draftFromSettings(result);
      notice = "Notification settings saved.";
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () => {
      alive = false;
      ++ticket;
      window.removeEventListener("anx:mutation-confirmed", confirmed);
    };
  });

  usePageTitle(() => "Notifications · Agent Nexus");
</script>

<SettingsLayout>
  <PageHeader title="Notifications">
    {#snippet subtitle()}
      Choose where this workspace reaches you when something needs your
      decision.
    {/snippet}
  </PageHeader>

  {#if !isHuman}
    <Callout tone="warn">
      Notification settings belong to people. Sign in as a person to change
      them.
    </Callout>
  {:else}
    <div
      use:durableForm={{
        target,
        value: snapshot(),
        read: snapshot,
        onRestore: restore,
        onReady: (ready) => {
          draftReady = ready;
        },
        checkpointClicks: false,
      }}
      onlocal-save-error={() => {
        saveError =
          "Local saving is unavailable. Your choices are still visible; copy them before closing this page.";
      }}
    >
      <MutationSendStatus {target} />

      {#if loadError}
        <InlineAlert class="mb-3">
          {loadError}
          <button
            type="button"
            class="ml-2 underline"
            onclick={() => void load()}>Try again</button
          >
        </InlineAlert>
      {/if}
      {#if saveError}
        <InlineAlert class="mb-3">{saveError}</InlineAlert>
      {/if}
      {#if notice && !pending}
        <p class="mb-3 text-sm text-secondary" role="status">{notice}</p>
      {/if}

      {#if loading && !settings}
        <p class="text-sm text-tertiary">Loading notification settings…</p>
      {:else if settings && available.length === 0}
        <EmptyState icon="bell" text="No notification channels are installed.">
          {#snippet action()}
            <span class="text-tertiary"
              >An operator needs to install a channel adapter for email or
              Telegram first. Once it is running, the channel appears here.</span
            >
          {/snippet}
        </EmptyState>
      {:else if settings && draft}
        <form
          class="space-y-6"
          onsubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          {#each draft.rows as row (row.channel)}
            {#if isPrincipalRow(row)}
              <fieldset class="notify-set">
                <legend class="pg-group-title"
                  >{channelLabel(row.channel, row.label)}</legend
                >
                <div class="pg-group">
                  <label class="pg-group-row">
                    <span class="pg-group-label">
                      Send notifications from this workspace
                      <small>
                        On by default. Off stops every one of these
                        notifications from this workspace; your other workspaces
                        are unaffected.
                      </small>
                    </span>
                    <span class="pg-group-control">
                      <input
                        type="checkbox"
                        data-testid="notify-{row.channel}-enabled"
                        disabled={Boolean(pending) || preparing}
                        checked={rowEnabled(row)}
                        onchange={(event) =>
                          setRowEnabled(row, event.currentTarget.checked)}
                      />
                    </span>
                  </label>
                  {#if row.manageUrl}
                    <a
                      class="pg-group-row"
                      href={row.manageUrl}
                      {...sameOrigin(row.manageUrl)
                        ? {}
                        : { target: "_blank", rel: "noopener noreferrer" }}
                      ><span class="pg-group-label"
                        >Choose which notifications this workspace sends</span
                      ><span class="pg-group-control" aria-hidden="true"
                        ><Icon name="chevR" /></span
                      ></a
                    >
                  {/if}
                </div>
              </fieldset>
            {:else}
              <fieldset class="notify-set">
                <legend class="pg-group-title"
                  >{channelLabel(row.channel, row.label)}</legend
                >
                <div class="pg-group">
                  <div class="pg-group-row notify-address">
                    <label
                      class="pg-group-label"
                      for="notify-{row.channel}-address"
                      >{addressLabel(row.channel)}</label
                    >
                    <input
                      id="notify-{row.channel}-address"
                      type={row.channel === "email" ? "email" : "text"}
                      autocomplete="off"
                      disabled={Boolean(pending) || preparing}
                      bind:value={row.address}
                      class="notify-input"
                    />
                  </div>
                  <label class="pg-group-row">
                    <span class="pg-group-label"
                      >Immediate alerts when a decision is overdue</span
                    >
                    <span class="pg-group-control">
                      <input
                        type="checkbox"
                        disabled={Boolean(pending) || preparing}
                        bind:checked={row.push_enabled}
                      />
                    </span>
                  </label>
                  <label class="pg-group-row">
                    <span class="pg-group-label">Daily digest</span>
                    <span class="pg-group-control">
                      <input
                        type="checkbox"
                        disabled={Boolean(pending) || preparing}
                        bind:checked={row.digest_enabled}
                      />
                    </span>
                  </label>
                </div>
                {#if problems[row.channel]}
                  <p class="pg-group-caption is-danger" role="alert">
                    {problems[row.channel]}
                  </p>
                {:else}
                  <p class="pg-group-caption">
                    Leave blank to stop notifications on this channel.
                  </p>
                {/if}
              </fieldset>
            {/if}
          {/each}
          <div class="flex justify-end gap-2">
            <Button
              variant="ghost"
              type="button"
              disabled={!dirty || Boolean(pending) || preparing}
              onclick={() => void discard()}>Discard changes</Button
            >
            <Button
              variant="primary"
              type="submit"
              disabled={!dirty ||
                Boolean(pending) ||
                preparing ||
                Object.keys(problems).length > 0}
              >{preparing ? "Saving…" : "Save"}</Button
            >
          </div>
        </form>
      {/if}
    </div>
  {/if}
</SettingsLayout>

<style>
  .notify-set {
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  .notify-set > legend {
    float: left;
    width: 100%;
  }
  .notify-set > legend + * {
    clear: both;
  }
  .notify-address {
    flex-wrap: wrap;
  }
  .notify-address .pg-group-label {
    flex: 0 0 9rem;
  }
  .notify-input {
    flex: 1 1 14rem;
    min-width: 0;
    height: var(--control-md);
    padding: 0 var(--space-10);
    border: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
    color: var(--text-primary);
    font-size: var(--text-sm);
  }
  .notify-input:focus {
    outline: 2px solid var(--accent);
    outline-offset: 0;
  }
  .pg-group-caption.is-danger {
    color: var(--status-danger);
  }
</style>
