<!-- time-guard: not-display: compares the UTC calendar-day wire value of the policy date; display goes through policyDay -->
<script>
  /**
   * "How I like to be asked": the workspace ask policy as a short
   * preferences sheet. The notes for agents come first, then three plain
   * controls, then every rule (and the raw JSON) behind Advanced, then the
   * version history. Core stores and enforces it; agents read it before
   * they ask. Nothing here judges an ask.
   *
   * The whole sheet is a device draft (`ask-policy:settings`) that restores
   * on reload; Save persists the complete request before it is sent. A save
   * that meets a newer version keeps the reader's text and shows the newer
   * version beside it to merge.
   */
  import { onMount } from "svelte";
  import { get } from "svelte/store";
  import { page } from "$app/stores";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession";
  import {
    actorRegistry,
    agentRegistry,
    humanizeUnmappedActorIdForUi,
    lookupActorDisplayName,
    principalRegistry,
  } from "$lib/actorSession";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { copyText } from "$lib/clipboard.js";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import { localWorkEpoch, saveLocalWork } from "$lib/localWorkStore.js";
  import { discardMutation, mutationOutbox } from "$lib/mutationOutbox.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import InlineAlert from "$lib/components/InlineAlert.svelte";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import Time from "$lib/time/Time.svelte";
  import AskPolicyControls from "$lib/components/decide/AskPolicyControls.svelte";
  import AskPolicyConflict from "$lib/components/decide/AskPolicyConflict.svelte";
  import AskPolicyHistory from "$lib/components/decide/AskPolicyHistory.svelte";
  import {
    NOTES_EXAMPLE,
    STRICTNESS,
    draftDirty,
    draftEdited,
    draftFromPolicy,
    enforceFrom,
    enforcesAnything,
    parseRules,
    rulesText,
    soloFounderPreset,
    strictness,
  } from "$lib/askPolicy.js";
  import { policyDay, ruleSentences } from "$lib/askPolicyDiff.js";
  import {
    ASK_POLICY_TARGET as target,
    askPolicy,
    enqueuePolicyEdit,
    loadAskPolicy,
    watchAskPolicyConfirmations,
  } from "$lib/askPolicyWork.js";
  import { POLICY_EDIT, policyEditConflict } from "$lib/askPolicySend.js";

  usePageTitle(() => "How I like to be asked");

  let href = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  let draft = $state(null);
  let draftReady = $state(false);
  let preparing = $state(false);
  let saveError = $state("");
  let reviewingLatest = $state(false);
  let notice = $state("");
  /** On version 0 the reader chose to write their own instead of a preset. */
  let writing = $state(false);
  /** The newer version shown beside the reader's edits, to merge. */
  let reviewing = $state(null);

  let readOnly = $derived(
    Boolean($authenticatedAgent) &&
      !isHumanWorkspacePrincipal($authenticatedAgent),
  );
  let policy = $derived(
    $askPolicy.scope === $localWorkScope ? $askPolicy.data : null,
  );
  let loadState = $derived(
    $askPolicy.scope === $localWorkScope ? $askPolicy.state : "loading",
  );
  let active = $derived(policy?.active ?? null);
  let waiting = $derived(
    (policy?.proposed ?? []).filter((v) => v?.status === "proposed").length,
  );
  let pending = $derived($mutationOutbox.find((row) => row.target === target));
  let conflict = $derived(policyEditConflict(pending));
  let parsed = $derived(parseRules(draft?.rules_text ?? ""));
  let dirty = $derived(draftDirty(draft, active));
  let stale = $derived(
    Boolean(draft && active) &&
      Number(draft.base_version) !== Number(active.version),
  );
  let unset = $derived(
    Number(active?.version) === 0 && !writing && !draftEdited(draft),
  );
  let locked = $derived(
    readOnly || !draftReady || Boolean(pending) || preparing || reviewingLatest,
  );
  let canSave = $derived(
    dirty && !locked && !stale && !parsed.error && Boolean(draft),
  );
  let sentences = $derived(ruleSentences(parsed.rules ?? draft?.rules));
  let notesLength = $derived([...(draft?.notes_md ?? "")].length);
  let savedBy = $derived.by(() => {
    const id = String(active?.decided_by || active?.created_by || "")
      .trim()
      .replace(/^actor:/, "");
    const name = lookupActorDisplayName(
      id,
      $actorRegistry,
      $principalRegistry,
      $agentRegistry,
    );
    return name &&
      name !== "Unknown actor" &&
      name !== humanizeUnmappedActorIdForUi(id)
      ? name
      : "someone";
  });
  let modeLabel = $derived(
    STRICTNESS.find((row) => row.value === strictness(active?.rules))?.label ??
      "Off",
  );
  /** Shown only while a date still holds enforcement back. */
  let startsOn = $derived(
    enforcesAnything(active?.rules) &&
      enforceFrom(active?.rules) > new Date().toISOString().slice(0, 10)
      ? policyDay(enforceFrom(active.rules))
      : "",
  );

  const snapshot = () => (draft ? JSON.parse(JSON.stringify(draft)) : null);

  function restore(value, reason = "", detail = null) {
    if (reason === "confirmed" && detail?.result?.version) {
      draft = draftFromPolicy(detail.result);
      return;
    }
    if (reason === "privacy") {
      draft = null;
      reviewing = null;
      reviewingLatest = false;
      writing = false;
      saveError = "";
      notice = "";
      return;
    }
    if (!value) {
      draft = active ? draftFromPolicy(active) : null;
      return;
    }
    draft = value;
  }

  // An untouched copy follows the version in use; edits wait for the reader.
  $effect(() => {
    if (!draftReady || !active) return;
    if (
      !draft ||
      (!draftEdited(draft) &&
        Number(draft.base_version) !== Number(active.version))
    )
      draft = draftFromPolicy(active);
  });

  $effect(() => {
    if ($localWorkScope) void loadAskPolicy({ force: true });
  });

  onMount(() => {
    watchAskPolicyConfirmations();
    const confirmed = (event) => {
      const { operation, result, scope } = event.detail ?? {};
      if (
        operation !== POLICY_EDIT ||
        scope !== get(localWorkScope) ||
        event.detail.target !== target ||
        !result?.version
      )
        return;
      notice = "Saved.";
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmed);
  });

  async function checkpoint(value = snapshot()) {
    const scope = get(localWorkScope);
    const epoch = localWorkEpoch(scope);
    await saveLocalWork(scope, "draft", target, value, { epoch });
    return scope === get(localWorkScope) && epoch === localWorkEpoch(scope);
  }

  async function save() {
    if (!canSave) return;
    preparing = true;
    saveError = "";
    notice = "";
    const value = snapshot();
    try {
      if (!(await checkpoint(value))) return;
      await enqueuePolicyEdit(value, { href: window.location.pathname });
      reviewing = null;
    } catch (error) {
      saveError = error?.localPersistence
        ? "This device couldn’t keep a copy, so nothing was sent. Copy your notes before closing this tab."
        : "Your preferences are still here. Try saving again.";
    } finally {
      preparing = false;
    }
  }

  /** Show the version in use beside the reader's edits and save from it. */
  async function review() {
    if (reviewingLatest) return;
    reviewingLatest = true;
    saveError = "";
    const scope = get(localWorkScope);
    const failed = conflict ? pending : null;
    try {
      const latest = (await loadAskPolicy({ force: true }))?.active;
      if (scope !== get(localWorkScope) || !draft) return;
      if (!latest) {
        saveError = "The latest preferences couldn’t be loaded. Try again.";
        return;
      }
      const value = { ...snapshot(), base_version: Number(latest.version) };
      if (!(await checkpoint(value))) return;
      if (failed) await discardMutation(failed.key);
      if (scope !== get(localWorkScope)) return;
      draft = value;
      reviewing = latest;
    } catch {
      saveError =
        "Your edits are still here, but this device couldn’t update its copy.";
    } finally {
      if (scope === get(localWorkScope)) reviewingLatest = false;
    }
  }

  async function discard() {
    if (locked || !active) return;
    draft = draftFromPolicy(active);
    reviewing = null;
    saveError = "";
    try {
      await checkpoint();
    } catch {
      saveError =
        "The saved copy couldn’t be cleared. Your text is still here.";
    }
  }

  async function startFromPreset() {
    if (locked) return;
    const rules = soloFounderPreset(Date.now());
    draft = {
      ...draftFromPolicy(active),
      rules,
      rules_text: rulesText(rules),
      notes_md: draft?.notes_md ?? "",
      change_note: "Start from the solo-founder preset",
    };
    writing = true;
    await save();
  }

  function setRules(next) {
    draft.rules = next;
    draft.rules_text = rulesText(next);
  }

  function rulesTyped(event) {
    const result = parseRules(event.currentTarget.value);
    if (result.rules) draft.rules = result.rules;
  }
</script>

<div class="mx-auto w-full max-w-2xl space-y-6 pb-10 sm:px-2 sm:py-4">
  <header class="space-y-1">
    <a
      class="inline-flex items-center text-micro text-fg-muted hover:text-fg max-lg:min-h-11"
      href={href("/decide")}>← Decide</a
    >
    <h1 class="m-0 text-title text-fg">How I like to be asked</h1>
    {#if active}
      <p class="m-0 text-meta text-fg-muted" data-ask-policy-summary>
        {#if Number(active.version) === 0}
          No workspace preferences yet.
        {:else}
          Version {active.version} · {modeLabel}{#if startsOn}{" "}
            · enforcing from {startsOn}{/if}{#if active.decided_at}{" "}
            · saved <Time value={active.decided_at} /> by {savedBy}{/if}
        {/if}
      </p>
    {/if}
    {#if waiting}
      <p class="m-0 text-meta">
        <a class="ui-prose-link" href={href("/decide")}
          >{waiting === 1
            ? "1 proposed change is waiting in Decide"
            : `${waiting} proposed changes are waiting in Decide`}</a
        >
      </p>
    {/if}
  </header>

  {#if readOnly}
    <InlineAlert variant="warn">
      Only people can change these preferences. Agents can propose a change for
      you to review in Decide.
    </InlineAlert>
  {/if}

  {#if loadState === "failed" && !active}
    <InlineAlert>
      Your preferences couldn’t be loaded.
      <button
        type="button"
        class="ml-1 underline"
        onclick={() => loadAskPolicy({ force: true })}>Try again</button
      >
    </InlineAlert>
  {:else if !active || !draft}
    <p class="text-meta text-fg-muted">Loading your preferences…</p>
  {/if}

  <div
    class="space-y-6"
    data-anx-save-scope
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
        "This device isn’t keeping a copy of your edits. Copy your notes before closing this page.";
    }}
  >
    {#if active && draft && unset}
      <section
        class="space-y-3 rounded-md border border-line-subtle bg-panel px-5 py-6"
        data-ask-policy-empty
      >
        <h2 class="m-0 text-body font-medium text-fg">
          Tell agents how you like to be asked
        </h2>
        <p class="m-0 max-w-prose text-meta text-fg-muted">
          The solo-founder preset asks for a topic, a deadline, a default and a
          recommendation, keeps asks short, and wants a link with every
          approval. For the first 22 days agents only get warnings.
        </p>
        <div class="flex flex-wrap items-center gap-2 pt-1">
          <button
            type="button"
            class="ui-btn-primary max-lg:min-h-11"
            disabled={locked}
            data-ask-policy-preset
            onclick={startFromPreset}>Start from the solo-founder preset</button
          >
          <button
            type="button"
            class="ui-btn-secondary max-lg:min-h-11"
            disabled={locked}
            onclick={() => (writing = true)}>Write my own</button
          >
        </div>
      </section>
    {:else if active && draft}
      {#if conflict || stale}
        <InlineAlert variant="warn">
          {conflict
            ? "Someone saved these preferences after you started. Your version is kept here."
            : `Your edits started from version ${draft.base_version}. Version ${active.version} is in use now.`}
          <button
            type="button"
            class="ml-1 font-medium underline"
            data-ask-policy-review
            disabled={reviewingLatest}
            onclick={review}
            >{reviewingLatest ? "Loading latest…" : "Review the latest"}</button
          >
        </InlineAlert>
      {:else if reviewing}
        <AskPolicyConflict
          latest={reviewing}
          {draft}
          ondone={() => (reviewing = null)}
        />
      {/if}

      <form
        class="space-y-6"
        onsubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <section class="space-y-1.5">
          <label
            class="block text-meta font-medium text-fg"
            for="ask-policy-notes">Notes for agents</label
          >
          <p class="m-0 text-micro text-fg-muted" id="ask-policy-notes-help">
            Agents read this before they ask you anything. Plain words are fine.
          </p>
          <textarea
            id="ask-policy-notes"
            class="ui-input min-h-44 text-body leading-relaxed"
            aria-describedby="ask-policy-notes-help"
            placeholder={NOTES_EXAMPLE}
            maxlength="8000"
            readonly={locked}
            bind:value={draft.notes_md}
            data-ask-policy-notes
          ></textarea>
          {#if notesLength > 7000}
            <p class="m-0 text-right text-micro text-fg-muted">
              {notesLength} of 8000 characters
            </p>
          {/if}
        </section>

        {#if parsed.error}
          <p class="m-0 text-micro text-fg-muted">
            Fix the rules under Advanced to use these controls again.
          </p>
        {/if}
        <AskPolicyControls
          rules={draft.rules}
          disabled={locked || Boolean(parsed.error)}
          onchange={setRules}
        />

        <details class="group rounded-md border border-line-subtle bg-panel">
          <summary
            class="flex cursor-pointer list-none items-center gap-2 px-4 py-3 text-meta text-fg max-lg:min-h-11 [&::-webkit-details-marker]:hidden"
          >
            <span
              class="text-fg-subtle transition-transform group-open:rotate-90 motion-reduce:transition-none"
              aria-hidden="true">›</span
            >
            <span class="font-medium">Advanced</span>
            <span class="text-fg-muted">· all {sentences.length} rules</span>
          </summary>
          <div class="space-y-3 border-t border-line-subtle px-4 py-3">
            <ul class="m-0 list-disc space-y-1 pl-4 text-meta text-fg">
              {#each sentences as rule (rule.key)}
                <li>{rule.text}</li>
              {/each}
            </ul>
            <label class="block space-y-1">
              <span class="block text-micro font-medium text-fg-muted"
                >Rules as JSON</span
              >
              <textarea
                class="ui-input min-h-72 font-mono text-mono"
                spellcheck="false"
                aria-invalid={parsed.error ? "true" : undefined}
                aria-describedby={parsed.error
                  ? "ask-policy-rules-error"
                  : undefined}
                disabled={locked}
                bind:value={draft.rules_text}
                oninput={rulesTyped}
                data-ask-policy-rules
              ></textarea>
            </label>
            {#if parsed.error}
              <p
                id="ask-policy-rules-error"
                class="m-0 text-meta text-danger-text"
                role="alert"
              >
                {parsed.error}
              </p>
            {/if}
          </div>
        </details>

        {#if pending && !conflict}
          <MutationSendStatus entry={pending} />
        {/if}
        {#if saveError}
          <InlineAlert>
            {saveError}
            <button
              type="button"
              class="ml-1 underline"
              onclick={async () => {
                notice = (await copyText(draft.notes_md))
                  ? "Notes copied."
                  : "Select and copy your notes from the field above.";
              }}>Copy notes</button
            >
          </InlineAlert>
        {/if}
        {#if notice && !pending}
          <p class="m-0 text-meta text-ok-text" role="status">{notice}</p>
        {/if}

        <div
          class="flex flex-wrap items-end gap-3 border-t border-line-subtle pt-4"
        >
          <label class="min-w-0 flex-1 basis-56 space-y-1">
            <span class="block text-micro font-medium text-fg-muted"
              >What changed (optional, for the history)</span
            >
            <input
              class="ui-input"
              maxlength="500"
              disabled={locked}
              bind:value={draft.change_note}
            />
          </label>
          <div class="flex gap-2">
            <button
              type="button"
              class="ui-btn-secondary max-lg:min-h-11"
              disabled={!dirty || locked}
              onclick={discard}>Discard changes</button
            >
            <button
              type="submit"
              class="ui-btn-primary max-lg:min-h-11"
              disabled={!canSave}
              data-anx-save-shortcut
              data-ask-policy-save>{preparing ? "Saving…" : "Save"}</button
            >
          </div>
        </div>
      </form>
    {/if}
  </div>

  {#if active && Number(active.version) > 0}
    <AskPolicyHistory
      {active}
      href={href("/decide/preferences")}
      disabled={readOnly}
    />
  {/if}
</div>
