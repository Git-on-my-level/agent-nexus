<script>
  import { get } from "svelte/store";
  import { onMount, tick } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import ActorLabel from "$lib/components/ActorLabel.svelte";
  import ConfirmModal from "$lib/components/ConfirmModal.svelte";
  import DocumentLifecycleWork from "$lib/components/DocumentLifecycleWork.svelte";
  import WorkspaceResourceTopRow from "$lib/components/WorkspaceResourceTopRow.svelte";
  import DocumentDiscussionRail from "$lib/components/document-detail/DocumentDiscussionRail.svelte";
  import DocBody from "$lib/components/docs/DocBody.svelte";
  import DocBreadcrumb from "$lib/components/docs/DocBreadcrumb.svelte";
  import DocCommentMarks from "$lib/components/docs/DocCommentMarks.svelte";
  import DocHistorySheet from "$lib/components/docs/DocHistorySheet.svelte";
  import DocLifecycleNotice from "$lib/components/docs/DocLifecycleNotice.svelte";
  import DocOutline from "$lib/components/docs/DocOutline.svelte";
  import DocReaderActions from "$lib/components/docs/DocReaderActions.svelte";
  import DocRevisionEditor from "$lib/components/docs/DocRevisionEditor.svelte";
  import DocRevisionList from "$lib/components/docs/DocRevisionList.svelte";
  import DocSelectionComment from "$lib/components/docs/DocSelectionComment.svelte";
  import DocSourceTags from "$lib/components/docs/DocSourceTags.svelte";
  import DocTitleEditor from "$lib/components/docs/DocTitleEditor.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import Skeleton from "$lib/components/state/Skeleton.svelte";
  import {
    actorRegistry,
    lookupActorDisplayName,
    principalRegistry,
  } from "$lib/actorSession";
  import { coreClient } from "$lib/coreClient";
  import { buildDocumentCommentFields } from "$lib/documentCommentAnchor.js";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import { extractDocumentOutline } from "$lib/markdown.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import {
    resourceCopyValue,
    resourceDisplayLabel,
    resourceRouteSegment,
  } from "$lib/resourceIdentity.js";
  import Time from "$lib/time/Time.svelte";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";
  import {
    parseVisualReport,
    visualReportContentText,
  } from "$lib/visualReports.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import {
    downloadReportHtml,
    installPrintShortcutCleanup,
    printReport,
  } from "$lib/reportExportSession.js";

  let { data } = $props();

  let documentId = $derived($page.params.documentId);
  let organizationSlug = $derived($page.params.organization);
  let workspaceSlug = $derived($page.params.workspace);
  let requestedRevisionId = $derived(
    String($page.url.searchParams.get("revision") ?? "").trim(),
  );
  let actorName = $derived((id) =>
    lookupActorDisplayName(id, $actorRegistry, $principalRegistry),
  );
  let workspaceHref = $derived(
    bindWorkspaceHref(organizationSlug, workspaceSlug),
  );

  let document = $state(null);
  let headRevision = $state(null);
  let revisions = $state([]);
  let selectedRevision = $state(null);
  let loading = $state(false);
  let historyLoading = $state(false);
  let loadError = $state("");
  let loadedDocumentId = $state("");
  /** Version history sheet, for documents without a discussion thread. */
  let historyOpen = $state(false);
  /** With a thread, revisions share the discussion rail (`discussion` vs `revisions`). */
  let docRailSidePanel = $state(
    /** @type {'discussion' | 'revisions'} */ ("discussion"),
  );
  let editOpen = $state(false);
  let loadingSelectedRevisionKey = $state("");
  let confirmModal = $state({ open: false, action: "" });
  let docLifecycleBusy = $state(false);
  let lifecycleWork = $state();
  let documentLoadRequestId = 0;
  let documentHistoryRequestId = 0;

  let revisionTarget = $derived(
    `document:${document?.id || documentId}:revision`,
  );
  let titleTarget = $derived(`document:${document?.id || documentId}:title`);
  let documentRouteSegment = $derived(
    resourceRouteSegment(document, "document") || documentId,
  );
  /**
   * Public handle for `anx docs get`. `resourceRouteSegment` prefers
   * `document.handle` and never yields a bare UUID, so an empty value means
   * no stable handle exists and the copy affordance stays hidden.
   */
  let documentCliHandle = $derived(resourceRouteSegment(document, "document"));
  let documentTitle = $derived(resourceDisplayLabel(document, documentId));

  /** Rendered body root (selection comments, highlights, outline). */
  let docBodyMarkdownRoot = $state(null);
  /** Title, summary, status and body: what Export PDF prints. */
  let docPrintRoot = $state(null);
  let exporting = $state(false);
  let exportError = $state("");
  let selectionComment = $state();
  let pendingDocumentComment = $state(null);
  let discussionOpenSignal = $state(0);
  /** @type {{ posted: Array<{ eventId: string, quote: string }>, activeAnchoredCount: number }} */
  let documentAnchorContext = $state({ posted: [], activeAnchoredCount: 0 });

  let displayedContent = $derived(
    visualReportContentText(
      selectedRevision?.content ?? headRevision?.content ?? "",
    ),
  );
  let displayedRevision = $derived(selectedRevision ?? headRevision);
  let visualReport = $derived(parseVisualReport(displayedContent));
  /** Outline (H1-H3); only shown for longer docs. */
  let docOutline = $derived(extractDocumentOutline(displayedContent));
  let showOutline = $derived(
    !editOpen && !visualReport.recognized && docOutline.length >= 3,
  );
  let isViewingOldRevision = $derived(
    selectedRevision &&
      selectedRevision.revision_id !== headRevision?.revision_id,
  );
  // Only text documents can be edited in the textarea-based editor.
  // Structured and binary revisions must be updated via CLI/API.
  let headContentType = $derived(headRevision?.content_type ?? "text");
  let isTextEditable = $derived(
    headContentType === "text" || headContentType === "",
  );
  /**
   * Inline rename is only safe on the head of a text document that is not
   * trashed: renaming appends a revision reusing the head content.
   */
  let canEditTitle = $derived(
    Boolean(document) &&
      isTextEditable &&
      !document?.trashed_at &&
      !isViewingOldRevision,
  );

  onMount(() => {
    const confirmed = async (event) => {
      const entry = event.detail;
      if (
        entry.scope !== get(localWorkScope) ||
        ![revisionTarget, titleTarget].includes(entry.target) ||
        !entry.result?.document
      )
        return;
      // The editors close themselves when the confirmed draft is theirs.
      document = entry.result.document;
      headRevision = entry.result.revision ?? headRevision;
      selectedRevision = null;
      revisions = [];
      if (requestedRevisionId) await setRequestedRevision("");
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmed);
  });

  async function setRequestedRevision(revisionId = "") {
    const next = String(revisionId ?? "").trim();
    const url = new URL($page.url);
    if (next) url.searchParams.set("revision", next);
    else url.searchParams.delete("revision");
    await goto(`${url.pathname}${url.search}${url.hash}`, {
      replaceState: true,
      keepFocus: true,
      noScroll: true,
    });
  }

  $effect(() => {
    const id = documentId;
    if (id && id !== loadedDocumentId) loadDocument(id);
  });

  $effect(() => {
    documentId;
    confirmModal = { open: false, action: "" };
  });

  $effect(() => {
    if (!documentId || !headRevision?.revision_id) return;
    const revisionId = requestedRevisionId;
    if (!revisionId || revisionId === headRevision.revision_id) {
      if (selectedRevision) selectedRevision = null;
      return;
    }
    if (selectedRevision?.revision_id === revisionId) return;
    const cachedRevision = revisions.find(
      (rev) => rev.revision_id === revisionId,
    );
    if (cachedRevision?.content) {
      selectedRevision = cachedRevision;
      return;
    }
    void loadSelectedRevision(documentId, revisionId, cachedRevision ?? null);
  });

  function documentRouteKey(id = documentId) {
    return [organizationSlug, workspaceSlug, id].map((v) => String(v ?? ""));
  }

  function isCurrentDocumentRoute(routeKey) {
    const current = documentRouteKey();
    return routeKey.every((segment, index) => segment === current[index]);
  }

  async function loadDocument(targetId) {
    if (!targetId) return;
    const requestId = ++documentLoadRequestId;
    const routeKey = documentRouteKey(targetId);
    const isCurrent = () =>
      requestId === documentLoadRequestId && isCurrentDocumentRoute(routeKey);
    loading = true;
    loadError = "";
    loadedDocumentId = targetId;
    documentHistoryRequestId++;
    document = null;
    headRevision = null;
    revisions = [];
    selectedRevision = null;
    historyLoading = false;
    historyOpen = false;
    docRailSidePanel = "discussion";
    editOpen = false;
    try {
      const result = await coreClient.getDocument(targetId);
      if (!isCurrent()) return;
      document = result.document ?? null;
      headRevision = result.revision ?? null;
      if (!document) loadError = "Document not found.";
    } catch (e) {
      if (!isCurrent()) return;
      loadError = `Failed to load document: ${e instanceof Error ? e.message : String(e)}`;
      document = null;
      headRevision = null;
    } finally {
      if (isCurrent()) loading = false;
    }
  }

  /** Fetch the revision list once (history sheet or the rail's Revisions tab). */
  async function loadRevisionHistory() {
    if (!documentId || revisions.length > 0) return;
    historyLoading = true;
    const requestId = ++documentHistoryRequestId;
    const routeKey = documentRouteKey(documentId);
    const isCurrent = () =>
      requestId === documentHistoryRequestId &&
      isCurrentDocumentRoute(routeKey);
    try {
      const result = await coreClient.getDocumentHistory(documentId);
      if (!isCurrent()) return;
      revisions = (result.revisions ?? []).slice().reverse();
    } catch {
      if (isCurrent()) revisions = [];
    } finally {
      if (isCurrent()) historyLoading = false;
    }
  }

  function toggleHistorySheet() {
    if (!documentId || document?.thread_id) return;
    if (revisions.length > 0) {
      historyOpen = !historyOpen;
      return;
    }
    historyOpen = true;
    void loadRevisionHistory();
  }

  async function selectRevision(rev) {
    if (rev.revision_id === headRevision?.revision_id) {
      await setRequestedRevision("");
      return;
    }
    if (rev.content) selectedRevision = rev;
    await setRequestedRevision(rev.revision_id);
  }

  async function loadSelectedRevision(
    targetDocumentId,
    targetRevisionId,
    cachedRevision = null,
  ) {
    const requestKey = `${targetDocumentId}:${targetRevisionId}`;
    if (loadingSelectedRevisionKey === requestKey) return;
    loadingSelectedRevisionKey = requestKey;
    const stillWanted = () =>
      documentId === targetDocumentId &&
      requestedRevisionId === targetRevisionId;
    try {
      const result = await coreClient.getDocumentRevision(
        targetDocumentId,
        targetRevisionId,
      );
      if (!stillWanted()) return;
      const loaded = result.revision ?? cachedRevision;
      if (!loaded) {
        selectedRevision = null;
        return;
      }
      selectedRevision = loaded;
      const idx = revisions.findIndex(
        (r) => r.revision_id === targetRevisionId,
      );
      if (idx >= 0) {
        revisions[idx] = { ...revisions[idx], ...loaded };
      } else if (loaded.revision_id) {
        revisions = [...revisions, loaded];
      }
    } catch {
      if (stillWanted()) selectedRevision = cachedRevision;
    } finally {
      if (loadingSelectedRevisionKey === requestKey) {
        loadingSelectedRevisionKey = "";
      }
    }
  }

  function openEdit() {
    editOpen = true;
    historyOpen = false;
    docRailSidePanel = "discussion";
  }

  /** Re-read the head for an explicit "Use latest version" rebase. */
  const loadLatest = () => coreClient.getDocument(document.id);
  function applyLatest(result) {
    document = result.document ?? document;
    headRevision = result.revision ?? headRevision;
  }

  async function queueLifecycle(action) {
    confirmModal = { open: false, action: "" };
    if (!document || docLifecycleBusy) return;
    docLifecycleBusy = true;
    try {
      await lifecycleWork.queue([document], action);
    } catch {
      /* The saved composer retains the request and its error. */
    } finally {
      docLifecycleBusy = false;
    }
  }
  function handleConfirm() {
    const action = confirmModal.action;
    confirmModal = { open: false, action: "" };
    if (action === "archive" || action === "trash") void queueLifecycle(action);
  }

  /**
   * Esc clears a pending document text comment from anywhere on the page
   * (the rail's composer handles Esc when its textarea is focused).
   */
  $effect(() => {
    if (typeof window === "undefined") return;
    function onKey(e) {
      if (e.key === "Escape" && pendingDocumentComment)
        pendingDocumentComment = null;
    }
    window.document.addEventListener("keydown", onKey);
    return () => window.document.removeEventListener("keydown", onKey);
  });

  function focusCommentThreads(ids) {
    docRailSidePanel = "discussion";
    discussionOpenSignal += 1;
    void tick().then(() => {
      if (typeof window === "undefined") return;
      window.requestAnimationFrame(() => {
        window.document
          .getElementById(`message-${ids[0]}`)
          ?.scrollIntoView({ block: "center", behavior: "smooth" });
      });
    });
  }

  function beginDocumentTextComment(selectedText) {
    const t = String(selectedText ?? "").trim();
    if (!t || !document?.id || !displayedRevision?.revision_id) return;
    const fields = buildDocumentCommentFields({
      source: displayedContent,
      selectedText: t,
      documentId: document.id,
      revisionId: displayedRevision.revision_id,
      contentHash: String(displayedRevision.content_hash ?? "").trim(),
      isHeadRevision: !isViewingOldRevision,
    });
    pendingDocumentComment = {
      document_id: fields.document_id,
      revision_id: fields.revision_id,
      content_hash: fields.content_hash,
      selected_text: fields.selected_text,
      context_before: fields.context_before,
      context_after: fields.context_after,
      start_offset: fields.start_offset,
      end_offset: fields.end_offset,
      anchor_status: fields.anchor_status,
    };
    docRailSidePanel = "discussion";
    discussionOpenSignal += 1;
  }

  function clearDocumentTextComment() {
    pendingDocumentComment = null;
  }

  onMount(() => installPrintShortcutCleanup(() => docPrintRoot));

  async function runExport(action) {
    if (exporting) return;
    exporting = true;
    exportError = "";
    editOpen = false;
    try {
      await tick();
      await action();
    } catch (e) {
      exportError = `Export failed: ${e instanceof Error ? e.message : String(e)}`;
    } finally {
      exporting = false;
    }
  }

  function currentExportIdentity() {
    return `${document?.id ?? documentId}:${displayedRevision?.revision_id ?? ""}`;
  }

  function exportPdf() {
    void runExport(() =>
      printReport(() => docPrintRoot, { getIdentity: currentExportIdentity }),
    );
  }

  function exportHtml() {
    void runExport(() =>
      downloadReportHtml({
        getRoot: () =>
          docBodyMarkdownRoot?.querySelector(".visual-report") ?? null,
        getIdentity: currentExportIdentity,
        title: documentTitle,
        summary: String(document?.summary ?? "").trim(),
        meta: [
          displayedRevision?.revision_number
            ? `Version ${displayedRevision.revision_number}`
            : "",
          displayedRevision?.created_at
            ? `Updated ${formatAbsoluteDateTime(displayedRevision.created_at)}`
            : "",
        ],
        sourceUrl: $page.url.href,
      }),
    );
  }

  usePageTitle(
    () =>
      `${document?.title ? `${document.title} · Docs` : "Docs"} · Agent Nexus`,
  );
</script>

<DocumentLifecycleWork
  bind:this={lifecycleWork}
  target={`document:${document?.id || documentId}:lifecycle`}
  href={$page.url.pathname + $page.url.search}
  onconfirmed={(entry) => {
    if (entry.request.items.some((item) => item.id === document?.id))
      void loadDocument(documentId);
  }}
/>

{#snippet bareCrumb()}
  <nav class="doc-crumb" aria-label="Breadcrumb">
    <a class="hover:text-primary" href={workspaceHref("/docs")}>Docs</a>
    <span class="text-tertiary">/</span>
    <span class="min-w-0 truncate">{documentId}</span>
  </nav>
{/snippet}

{#if loading}
  {@render bareCrumb()}
  <div class="doc-loading" role="status" aria-busy="true">
    <span class="sr-only">Loading document</span>
    <Skeleton rows={6} />
  </div>
{:else if loadError}
  {@render bareCrumb()}
  <!-- Core errors carry raw ids and urls: wrap them instead of clipping. -->
  <Callout tone="danger">
    <span class="[overflow-wrap:anywhere]">{loadError}</span>
  </Callout>
{:else if document}
  {#snippet revisionPanel()}
    <DocRevisionList
      {revisions}
      headId={headRevision?.revision_id ?? ""}
      selectedId={displayedRevision?.revision_id ?? ""}
      loading={historyLoading}
      {actorName}
      onSelect={selectRevision}
    />
  {/snippet}

  <!--
    Compact shell (<1024px): `page-dock-layout` pins discussion at the bottom.
    From `lg` up the rail is fixed on the right (`DiscussionDrawer`), and
    `--mobile-only` releases the dock at that breakpoint only.
  -->
  <div
    class="doc-detail-layout flex flex-col lg:flex-row lg:items-start {document.thread_id
      ? 'doc-detail-layout--with-rail page-dock-layout page-dock-layout--mobile-only page-dock-layout--fixed-mobile-chat'
      : ''}"
  >
    <div
      class="doc-detail-main min-w-0 flex-1 {document.thread_id
        ? 'page-dock-scroll lg:pt-3 lg:pb-10'
        : ''}"
    >
      <div class="doc-detail-content-row flex gap-6 max-lg:flex-col">
        <div class="doc-detail-content doc-reader min-w-0 flex-1">
          <WorkspaceResourceTopRow
            breadcrumbAriaLabel="Breadcrumb and document status"
            dense
          >
            {#snippet breadcrumb()}
              <DocBreadcrumb
                {document}
                title={documentTitle}
                docsHref={workspaceHref("/docs")}
              />
            {/snippet}
            {#snippet actions()}
              <DocReaderActions
                {document}
                shareId={resourceCopyValue("document", document)}
                cliHandle={documentCliHandle}
                editable={isTextEditable}
                contentType={headContentType}
                busy={docLifecycleBusy}
                settingsHref={workspaceHref(
                  `/docs/${encodeURIComponent(documentRouteSegment)}/edit`,
                )}
                onEdit={openEdit}
                onHistory={toggleHistorySheet}
                onArchive={() =>
                  (confirmModal = { open: true, action: "archive" })}
                onTrash={() => (confirmModal = { open: true, action: "trash" })}
                onExportPdf={exportPdf}
                onExportHtml={visualReport.report ? exportHtml : null}
                {exporting}
              />
            {/snippet}
          </WorkspaceResourceTopRow>

          <div class="doc-reading" class:has-outline={showOutline}>
            <div class="doc-reading-main" bind:this={docPrintRoot}>
              {#if exportError}
                <Callout tone="danger" onDismiss={() => (exportError = "")}>
                  <span class="[overflow-wrap:anywhere]">{exportError}</span>
                </Callout>
              {/if}
              <DocLifecycleNotice
                {document}
                busy={docLifecycleBusy}
                {actorName}
                onRestore={() => void queueLifecycle("restore")}
                onUnarchive={() => void queueLifecycle("unarchive")}
              />

              <header class="doc-head">
                <DocTitleEditor
                  {document}
                  title={documentTitle}
                  {headRevision}
                  fallbackContent={displayedContent}
                  canEdit={canEditTitle}
                  target={titleTarget}
                  {loadLatest}
                  onLatest={applyLatest}
                />
                {#if String(document.summary ?? "").trim()}
                  <p class="doc-summary">{String(document.summary).trim()}</p>
                {/if}
                <DocSourceTags doc={document} class="mt-2" />
                <p class="doc-status">
                  <span class="text-secondary"
                    >v{displayedRevision?.revision_number ?? "—"}</span
                  >
                  <span aria-hidden="true">·</span>
                  <Time value={displayedRevision?.created_at} fallback="—" />
                  <span aria-hidden="true">·</span>
                  <ActorLabel
                    label={actorName(displayedRevision?.created_by)}
                    seed={displayedRevision?.created_by}
                    size="xs"
                    prefix="by"
                    nameClass="text-xs text-tertiary"
                  />
                </p>
              </header>

              {#if editOpen}
                <DocRevisionEditor
                  {document}
                  {headRevision}
                  target={revisionTarget}
                  {loadLatest}
                  onLatest={applyLatest}
                  onClose={() => (editOpen = false)}
                />
              {:else}
                {#if isViewingOldRevision}
                  <Callout tone="warn" icon="clock">
                    <span
                      >Viewing version {selectedRevision.revision_number} from
                      <Time value={selectedRevision.created_at} /></span
                    >
                    {#snippet actions()}
                      <button
                        class="doc-callout-link"
                        data-export-omit
                        onclick={() => void setRequestedRevision("")}
                        type="button">Return to current</button
                      >
                    {/snippet}
                  </Callout>
                {/if}
                <DocBody
                  bind:root={docBodyMarkdownRoot}
                  content={displayedContent}
                  {visualReport}
                  {documentId}
                  {documentTitle}
                  revisionRef={displayedRevision?.ref ?? ""}
                  onmouseup={() => selectionComment?.refresh()}
                />
              {/if}
            </div>
            {#if showOutline}
              <aside class="doc-reading-aside">
                <DocOutline
                  outline={docOutline}
                  root={docBodyMarkdownRoot}
                  content={displayedContent}
                />
              </aside>
            {/if}
          </div>
        </div>

        {#if historyOpen && !document.thread_id}
          <!-- In flow, never over the body: a floating layer used to cover
               the document and the "Return to current" notice. -->
          <DocHistorySheet onclose={() => (historyOpen = false)}>
            {@render revisionPanel()}
          </DocHistorySheet>
        {/if}
      </div>
    </div>
    {#if document.thread_id}
      <!-- Compact: the feed holds the dock; from `lg` up `lg:contents` lets
           the fixed rail join the row. -->
      <div class="page-dock-feed lg:contents">
        <DocumentDiscussionRail
          doc={document}
          bind:docSidePanel={docRailSidePanel}
          {revisionPanel}
          prepareRevisionHistory={loadRevisionHistory}
          {workspaceSlug}
          workspaceId={data?.workspaceId ?? ""}
          openSignal={discussionOpenSignal}
          {pendingDocumentComment}
          onPendingDocumentPostConsumed={clearDocumentTextComment}
          onClearPendingDocumentPost={clearDocumentTextComment}
          currentDocumentContent={displayedContent}
          onDocumentTextAnchorContextChange={(ctx) => {
            documentAnchorContext = ctx;
          }}
        />
      </div>
    {/if}
  </div>

  <DocCommentMarks
    root={docBodyMarkdownRoot}
    content={displayedContent}
    posted={documentAnchorContext.posted}
    pendingQuote={pendingDocumentComment?.selected_text ?? ""}
    onFocusMarks={focusCommentThreads}
  />
  <DocSelectionComment
    bind:this={selectionComment}
    root={docBodyMarkdownRoot}
    enabled={!editOpen && !document.trashed_at}
    showPill={Boolean(document.thread_id)}
    onComment={beginDocumentTextComment}
  />
{:else}
  <EmptyState icon="doc" text="Document not found." centered />
{/if}

<ConfirmModal
  open={confirmModal.open}
  title={confirmModal.action === "trash" ? "Move to trash" : "Archive document"}
  message={confirmModal.action === "trash"
    ? "This document will be moved to trash. You can restore it later."
    : "This document will be hidden from default views. You can unarchive it later."}
  confirmLabel={confirmModal.action === "trash" ? "Trash" : "Archive"}
  variant={confirmModal.action === "trash" ? "danger" : "warning"}
  busy={docLifecycleBusy}
  onconfirm={handleConfirm}
  oncancel={() => (confirmModal = { open: false, action: "" })}
/>

<style>
  .doc-crumb {
    display: flex;
    min-width: 0;
    align-items: center;
    gap: var(--space-6);
    margin-bottom: var(--space-8);
    font-size: var(--text-xs);
    color: var(--text-secondary);
  }
  .doc-loading {
    max-width: 72ch;
    margin-top: var(--space-24);
  }
  /* Reading column at the Inbox measure; the outline joins as a quiet
     aside from xl up (the same breakpoint the old outline used). */
  .doc-reading {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-40);
    margin-top: var(--space-16);
  }
  .doc-reading-main {
    display: flex;
    min-width: 0;
    flex-direction: column;
    gap: var(--space-16);
  }
  .doc-reading-aside {
    display: none;
  }
  @media (min-width: 1280px) {
    .doc-reading.has-outline {
      grid-template-columns: minmax(0, var(--measure)) 220px;
    }
    .doc-reading-aside {
      display: block;
    }
  }
  .doc-head {
    max-width: var(--measure);
  }
  .doc-summary {
    margin-top: var(--space-6);
    font-size: var(--text-md);
    line-height: var(--leading-snug);
    color: var(--text-secondary);
  }
  .doc-status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 var(--space-6);
    margin-top: var(--space-8);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
  }
  .doc-callout-link {
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    color: var(--accent-text);
    white-space: nowrap;
  }
</style>
