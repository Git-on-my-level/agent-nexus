<script>
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession";
  import Button from "$lib/components/Button.svelte";
  import { formatShortcut } from "$lib/keyboardHints.js";
  import ConfirmModal from "$lib/components/ConfirmModal.svelte";
  import InlineAlert from "$lib/components/InlineAlert.svelte";
  import { coreClient } from "$lib/coreClient";
  import Time from "$lib/time/Time.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import SettingsLayout from "$lib/components/page/SettingsLayout.svelte";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  let secrets = $state([]);
  let loading = $state(true);
  let pageError = $state("");

  let showCreateForm = $state(false);
  let newName = $state("");
  let newValue = $state("");
  let newDescription = $state("");
  let creating = $state(false);
  let createError = $state("");

  let deleteConfirm = $state({ open: false, id: "", name: "" });
  let deleting = $state("");

  let revealedSecrets = $state({});
  let revealingId = $state("");

  const agent = $derived($authenticatedAgent);
  const isHuman = $derived(isHumanWorkspacePrincipal(agent));

  $effect(() => {
    if (!isHuman) {
      loading = false;
      pageError = "";
      secrets = [];
      return;
    }
    void loadSecrets();
  });

  async function loadSecrets() {
    loading = true;
    pageError = "";
    try {
      const result = await coreClient.listSecrets();
      secrets = result.secrets ?? [];
    } catch (err) {
      pageError = err?.message ?? "Failed to load secrets";
    } finally {
      loading = false;
    }
  }

  async function handleCreate() {
    if (!newName.trim() || !newValue) return;
    creating = true;
    createError = "";
    try {
      const payload = { name: newName.trim(), value: newValue };
      if (newDescription.trim()) payload.description = newDescription.trim();
      await coreClient.createSecret(payload);
      newName = "";
      newValue = "";
      newDescription = "";
      showCreateForm = false;
      await loadSecrets();
    } catch (err) {
      createError = err?.message ?? "Failed to create secret";
    } finally {
      creating = false;
    }
  }

  async function handleDelete(id) {
    deleting = id;
    try {
      await coreClient.deleteSecret(id);
      const updated = { ...revealedSecrets };
      delete updated[id];
      revealedSecrets = updated;
      await loadSecrets();
    } catch (err) {
      pageError = err?.message ?? "Failed to delete secret";
    } finally {
      deleting = "";
    }
  }

  async function handleReveal(id) {
    revealingId = id;
    try {
      const result = await coreClient.revealSecret(id);
      revealedSecrets = { ...revealedSecrets, [id]: result.value };
    } catch (err) {
      pageError = err?.message ?? "Failed to reveal secret";
    } finally {
      revealingId = "";
    }
  }

  function hideReveal(id) {
    const updated = { ...revealedSecrets };
    delete updated[id];
    revealedSecrets = updated;
  }

  async function copyToClipboard(text) {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      // Fallback: ignored
    }
  }

  usePageTitle(() => "Secrets · Agent Nexus");
</script>

<SettingsLayout>
  <PageHeader title="Secrets">
    {#snippet subtitle()}
      <span class="hidden sm:inline"
        >Workspace credentials for agent use. Values are encrypted at rest.
        Reveals are logged in audit.</span
      >
    {/snippet}
    {#snippet actions()}
      {#if isHuman}
        <Button
          variant={showCreateForm ? "ghost" : "primary"}
          onclick={() => {
            showCreateForm = !showCreateForm;
          }}
        >
          {showCreateForm ? "Cancel" : "New secret"}
        </Button>
      {/if}
    {/snippet}
  </PageHeader>

  {#if pageError}
    <InlineAlert class="mb-3">
      {pageError}
    </InlineAlert>
  {/if}

  {#if showCreateForm}
    <section class="mb-8" data-anx-save-scope>
      <h2 class="pg-group-title">Create secret</h2>
      {#if createError}
        <InlineAlert class="mb-2" variant="danger">{createError}</InlineAlert>
      {/if}
      <div class="pg-group">
        <div class="pg-group-row secret-field">
          <label class="pg-group-label" for="secret-name">Name</label>
          <input
            id="secret-name"
            type="text"
            placeholder="OPENAI_API_KEY"
            bind:value={newName}
            class="secret-input font-mono"
          />
        </div>
        <div class="pg-group-row secret-field">
          <label class="pg-group-label" for="secret-value">Value</label>
          <input
            id="secret-value"
            type="password"
            placeholder="sk-..."
            bind:value={newValue}
            class="secret-input font-mono"
          />
        </div>
        <div class="pg-group-row secret-field">
          <label class="pg-group-label" for="secret-desc"
            >Description (optional)</label
          >
          <input
            id="secret-desc"
            type="text"
            placeholder="API key for the summarizer agent"
            bind:value={newDescription}
            class="secret-input"
          />
        </div>
      </div>
      <div class="mt-3 flex justify-end gap-2">
        <Button
          variant="ghost"
          onclick={() => {
            showCreateForm = false;
          }}>Cancel</Button
        >
        <Button
          variant="primary"
          disabled={creating || !newName.trim() || !newValue}
          onclick={handleCreate}
          saveShortcut
          aria-keyshortcuts="Meta+S Control+S"
          title={`Create (${formatShortcut("S")})`}
        >
          {creating ? "Creating..." : "Create"}
        </Button>
      </div>
    </section>
  {/if}

  {#if loading}
    <p class="py-8 text-center text-sm text-tertiary" role="status">
      Loading secrets...
    </p>
  {:else if secrets.length === 0}
    <EmptyState icon="shield" centered text="No secrets configured.">
      {#snippet action()}
        {#if isHuman}
          <p class="text-xs text-tertiary">
            Create a secret to store API keys and credentials for agent use.
          </p>
        {/if}
      {/snippet}
    </EmptyState>
  {:else}
    <div class="pg-group">
      {#each secrets as secret (secret.id)}
        {@const revealed = revealedSecrets[secret.id]}
        <!-- The actions carry a revealed value; below ~`sm` they take the
             whole row instead of squeezing the name to one letter a line. -->
        <div class="pg-group-row flex-wrap items-start">
          <div class="pg-group-label min-w-[10rem]">
            <span class="secret-name">{secret.name}</span>
            {#if secret.description}
              <small class="hidden sm:block">{secret.description}</small>
            {/if}
            <small>Updated <Time value={secret.updated_at} /></small>
          </div>
          <div
            class="pg-group-control min-w-0 flex-wrap justify-end"
            style="flex: 0 1 auto"
          >
            {#if revealed}
              <div class="secret-revealed">
                <code class="max-w-[200px] truncate font-mono text-micro"
                  >{revealed}</code
                >
                <button
                  class="secret-link"
                  onclick={() => copyToClipboard(revealed)}
                  type="button"
                  title="Copy"
                >
                  Copy
                </button>
                <button
                  class="secret-link is-quiet"
                  onclick={() => hideReveal(secret.id)}
                  type="button"
                >
                  Hide
                </button>
              </div>
            {:else}
              <button
                class="secret-link"
                disabled={revealingId === secret.id}
                onclick={() => handleReveal(secret.id)}
                type="button"
              >
                {revealingId === secret.id ? "Revealing..." : "Reveal"}
              </button>
            {/if}
            {#if isHuman}
              <Button
                variant="destructive"
                disabled={deleting === secret.id}
                onclick={() => {
                  deleteConfirm = {
                    open: true,
                    id: secret.id,
                    name: secret.name,
                  };
                }}
              >
                {deleting === secret.id ? "Deleting..." : "Delete"}
              </Button>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</SettingsLayout>

<ConfirmModal
  open={deleteConfirm.open}
  title="Delete secret"
  message={`Permanently delete "${deleteConfirm.name}"? This cannot be undone. Agents using this secret will lose access.`}
  confirmLabel="Delete"
  variant="danger"
  busy={deleting === deleteConfirm.id}
  onconfirm={() => {
    void handleDelete(deleteConfirm.id);
    deleteConfirm = { open: false, id: "", name: "" };
  }}
  oncancel={() => {
    deleteConfirm = { open: false, id: "", name: "" };
  }}
/>

<style>
  /* Descriptions can carry an unbroken token; wrap it, never clip it. */
  .pg-group-label {
    overflow-wrap: anywhere;
  }
  .secret-field {
    flex-wrap: wrap;
  }
  .secret-field .pg-group-label {
    flex: 0 0 11rem;
    color: var(--text-secondary);
  }
  .secret-input {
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
  .secret-input::placeholder {
    color: var(--text-tertiary);
  }
  .secret-input:focus {
    outline: 2px solid var(--accent);
    outline-offset: 0;
  }
  .secret-name {
    display: block;
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    color: var(--text-primary);
    overflow-wrap: anywhere;
  }
  .secret-revealed {
    display: flex;
    min-width: 0;
    align-items: center;
    gap: var(--space-6);
    padding: 2px var(--space-8);
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
    color: var(--text-primary);
  }
  .secret-link {
    padding: 2px var(--space-6);
    border-radius: var(--radius-xs);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    color: var(--accent-text);
    cursor: pointer;
  }
  .secret-link:hover {
    background: var(--bg-hover);
  }
  .secret-link.is-quiet {
    color: var(--text-secondary);
  }
  .secret-link:disabled {
    opacity: 0.5;
  }
</style>
