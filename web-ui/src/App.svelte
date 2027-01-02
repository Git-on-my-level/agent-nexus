<script>
  import { onMount } from "svelte";
  import TooltipHost from "$lib/components/TooltipHost.svelte";
  import DeskInboxShell from "$lib/components/inbox/DeskInboxShell.svelte";
  import SnapshotReport from "$lib/components/reports/SnapshotReport.svelte";
  import { createInboxThreadsClient } from "$lib/api/inboxThreads.js";
  import { theme } from "$lib/stores/theme.svelte.js";

  onMount(() => theme.start());

  const query = new URLSearchParams(location.search);
  const path = location.pathname;
  const dashMatch = /^\/(?:hosted\/)?dashboards\/([^/]+)\/([^/]+)$/.exec(path);
  const threadPathMatch =
    /^\/hosted\/o\/[^/]+\/w\/([^/]+)\/inbox\/([^/]+)$/.exec(path);
  const openParam = query.get("open") || "";
  const openSlash = openParam.indexOf("/");
  const openWorkspace = openSlash > 0 ? openParam.slice(0, openSlash) : "";
  const initialThreadId =
    (openSlash > 0 ? openParam.slice(openSlash + 1) : openParam) ||
    (threadPathMatch ? decodeURIComponent(threadPathMatch[2]) : "");
  const slug =
    query.get("dashboard") ||
    (dashMatch ? decodeURIComponent(dashMatch[2]) : "");
  let workspace = $state(
    query.get("workspace") ||
      (dashMatch ? decodeURIComponent(dashMatch[1]) : "") ||
      openWorkspace ||
      (threadPathMatch ? decodeURIComponent(threadPathMatch[1]) : "") ||
      "local",
  );
  let token = $state("");
  let host = $state(null);
  let report = $state(null);
  let busy = $state(false);
  let error = $state("");

  // This page serves dashboards itself, without the hosted routes.
  function resolveDashboardLink({ workspace, slug, entity, panel_id }) {
    const query = new URLSearchParams({ dashboard: slug, workspace });
    if (entity) query.set("entity", entity);
    return `/?${query}` + (panel_id ? `#${encodeURIComponent(panel_id)}` : "");
  }

  async function connect(event) {
    event.preventDefault();
    busy = true;
    try {
      const basePrefix = "/v2/" + encodeURIComponent(workspace);
      const authorization = "Bearer " + token;
      const headers = () => ({ authorization });
      if (slug) {
        const res = await fetch(basePrefix + "/dashboards/" + encodeURIComponent(slug), { headers: headers() });
        if (!res.ok) throw new Error();
        report = (await res.json()).report;
      } else {
        const client = createInboxThreadsClient({ basePrefix, headers });
        await client.list();
        const bytes = new TextEncoder().encode(JSON.stringify([workspace, token]));
        const principalKey = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", bytes))).join("-");
        host = { client, principalKey, resolveDashboardLink, initialThreadId };
      }
      token = "";
    } catch {
      error = "Check the workspace, human token and dashboard name. Use HTTPS or localhost.";
    } finally {
      busy = false;
    }
  }
</script>

{#if host}
  <div class="inbox"><DeskInboxShell {host} /></div>
{:else if report}
  <main class="report">
    <a href="/">Inbox</a>
    <SnapshotReport {report} />
  </main>
{:else}
  <form onsubmit={connect}>
    <h1>{slug || "Decision Desk"}</h1>
    <label>Workspace <input required pattern="[a-zA-Z0-9_\-]+" bind:value={workspace} /></label>
    <label>Human token <input type="password" required bind:value={token} /></label>
    <button disabled={busy}>Open</button>
    {#if error}<p role="alert">{error}</p>{/if}
  </form>
  {#if !slug}
    <form><label>Dashboard slug <input name="dashboard" required /></label><button>View dashboard</button></form>
  {/if}
{/if}
<TooltipHost />

<style>
  .inbox { height: 100dvh; }
  .report { max-width: 72rem; margin: 0 auto; padding: 2rem 1.25rem; display: grid; gap: 1rem; }
  .report > a { color: var(--text-secondary); font-size: var(--text-sm); }
  form { margin: 8vh auto; max-width: 24rem; padding: 1rem; display: grid; gap: 1rem; }
  input, button { display: block; width: 100%; border: 1px solid var(--line); padding: .6rem; border-radius: .5rem; }
  button { background: var(--bg-inverse); color: var(--bg-surface); }
</style>
