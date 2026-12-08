<script>
  import { onMount } from "svelte";
  import { page } from "$app/stores";
  import { coreClient } from "$lib/coreClient";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { resourceRouteSegment } from "$lib/resourceIdentity.js";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import ListRow from "$lib/components/page/ListRow.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import SettingsLayout from "$lib/components/page/SettingsLayout.svelte";
  import Skeleton from "$lib/components/state/Skeleton.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import { listAllPages } from "$lib/listAllPages.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  let groups = $state(null);
  let error = $state("");
  let href = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  async function load() {
    error = "";
    try {
      const [boards, cards, topics, docs] = await Promise.all([
        listAllPages(
          (cursor) =>
            coreClient.listBoards({ state: ["archived"], limit: 200, cursor }),
          "boards",
        ),
        listAllPages(
          (cursor) =>
            coreClient.listCards({ state: ["archived"], limit: 50, cursor }),
          "cards",
          200,
        ),
        listAllPages(
          (cursor) =>
            coreClient.listTopics({ state: ["archived"], limit: 200, cursor }),
          "topics",
        ),
        listAllPages(
          (cursor) =>
            coreClient.listDocuments({
              state: ["archived"],
              limit: 200,
              cursor,
            }),
          "documents",
        ),
      ]);
      groups = [
        {
          title: "Groups",
          items: (boards.boards || []).map((item) => item.board || item),
          kind: "board",
          route: "/threads/",
          partial: boards.has_more,
        },
        {
          title: "Cards",
          items: cards.cards || [],
          kind: "card",
          route: "/initiatives/",
          partial: cards.has_more,
        },
        {
          title: "Projects",
          items: topics.topics || [],
          kind: "topic",
          route: "/threads/",
          partial: topics.has_more,
        },
        {
          title: "Documents",
          items: docs.documents || [],
          kind: "document",
          route: "/docs/",
          partial: docs.has_more,
        },
      ];
    } catch (e) {
      error = e instanceof Error ? e.message : "Archive could not be loaded.";
    }
  }
  function itemHref(group, item) {
    const segment =
      group.kind === "board" || group.kind === "topic"
        ? item.thread_id ||
          String(item.thread_ref || "").replace(/^thread:/, "")
        : resourceRouteSegment(item, group.kind);
    return href(group.route + encodeURIComponent(segment));
  }
  onMount(() => {
    void load();
  });

  usePageTitle(() => "Archive · Agent Nexus");
</script>

<SettingsLayout>
  <!-- No subtitle: "Archived work and context remain available here" under a
       heading reading "Archive" is the heading again. -->
  <PageHeader title="Archive" />
  {#if error}<StateError
      title="Archive is unavailable"
      message={error}
      onretry={load}
    />
  {:else if !groups}<Skeleton rows={6} />
  {:else}
    {#each groups as group (group.kind)}
      <Section
        label={group.title}
        count={group.items.length || null}
        quiet={group.items.length || group.partial ? "" : "Nothing archived."}
      >
        {#if group.partial}
          <div class="mb-2">
            <Callout tone="warn">Some archived items are not shown.</Callout>
          </div>
        {/if}
        <div class="pg-list">
          {#each group.items as item (item.ref || item.id)}
            <ListRow
              href={itemHref(group, item)}
              title={item.title || item.ref}
            />
          {/each}
        </div>
      </Section>
    {/each}
  {/if}
</SettingsLayout>
