<script>
  import { coreClient } from "$lib/coreClient";
  import { splitTypedRef } from "$lib/typedRef.js";
  import Tag from "$lib/components/page/Tag.svelte";

  /**
   * Breadcrumb content for a document: Docs › parent topic (when the doc is
   * anchored to a topic ref; fetched once per topic id, a failure falls back
   * to the doc-only crumb) › title · state tag. Rendered inside
   * WorkspaceResourceTopRow's breadcrumb nav.
   * @type {{ document: any, title: string, docsHref: string }}
   */
  let { document, title, docsHref } = $props();

  let parentTopic = $state(
    /** @type {{ id: string, title: string } | null} */ (null),
  );
  // Non-reactive guard: which topic id the last fetch was for.
  const loaded = { for: "" };

  const parentTopicId = $derived.by(() => {
    const ref = String(document?.subject_ref ?? "").trim();
    if (!ref) return "";
    const { prefix, id } = splitTypedRef(ref);
    return prefix === "topic" && id ? String(id) : "";
  });

  $effect(() => {
    const tid = parentTopicId;
    if (!tid) {
      parentTopic = null;
      loaded.for = "";
      return;
    }
    if (loaded.for === tid) return;
    loaded.for = tid;
    void (async () => {
      try {
        const result = await coreClient.getTopic(tid);
        const t = result?.topic ?? result ?? null;
        if (loaded.for !== tid) return;
        parentTopic = {
          id: tid,
          title:
            t && String(t.id ?? "") === tid
              ? String(t.title ?? "").trim() || tid
              : tid,
        };
      } catch {
        if (loaded.for === tid) parentTopic = null;
      }
    })();
  });

  const STATE_LABEL = {
    active: "Active",
    archived: "Archived",
    trashed: "Trashed",
  };
  const STATE_TONE = { active: "ok", archived: "warn", trashed: "danger" };
</script>

<a class="shrink-0 transition-colors hover:text-primary" href={docsHref}>Docs</a
>
{#if parentTopic}
  <!-- The middle crumb collapses below `sm`, where the action row leaves the
       breadcrumb too little space. -->
  <span class="hidden shrink-0 text-tertiary sm:inline">/</span>
  <span
    class="hidden min-w-0 shrink truncate sm:inline sm:max-w-[12rem]"
    title={parentTopic.title}
  >
    {parentTopic.title}
  </span>
{/if}
<span class="shrink-0 text-tertiary">/</span>
<!-- `overflow-hidden`: the state tag cannot shrink, so the title truncates
     first and the tag never paints over the actions. -->
<div class="flex min-h-0 min-w-0 flex-1 items-center gap-1.5 overflow-hidden">
  <span class="min-w-0 shrink truncate" aria-current="page" {title}>
    {title}
  </span>
  {#if document.state}
    <Tag
      text={STATE_LABEL[document.state] ?? document.state}
      tone={STATE_TONE[document.state] ?? ""}
    />
  {/if}
</div>
