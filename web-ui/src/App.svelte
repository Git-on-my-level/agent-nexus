<script>
  import DeskInboxShell from "$lib/components/inbox/DeskInboxShell.svelte";
  import SnapshotReport from "$lib/components/reports/SnapshotReport.svelte";
  import { createInboxThreadsClient } from "$lib/api/inboxThreads.js";

  const slug = new URLSearchParams(location.search).get("dashboard");
  let workspace = $state("local");
  let token = $state("");
  let host = $state(null);
  let report = $state(null);
  let busy = $state(false);
  let error = $state("");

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
        host = { client, principalKey };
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
  <DeskInboxShell {host} />
{:else if report}
  <a href="/">Inbox</a>
  <SnapshotReport {report} />
{:else}
  <form onsubmit={connect}>
    <h1>{slug || "Decision Desk"}</h1>
    <label>Workspace <input required pattern="[a-zA-Z0-9_-]+" bind:value={workspace} /></label>
    <label>Human token <input type="password" required bind:value={token} /></label>
    <button disabled={busy}>Open</button>
    {#if error}<p role="alert">{error}</p>{/if}
  </form>
  {#if !slug}
    <form><label>Dashboard slug <input name="dashboard" required /></label><button>View dashboard</button></form>
  {/if}
{/if}

<style>
  form { margin: 8vh auto; max-width: 24rem; padding: 1rem; display: grid; gap: 1rem; }
  input, button { display: block; width: 100%; border: 1px solid var(--line); padding: .6rem; border-radius: .5rem; }
  button { background: var(--bg-inverse); color: var(--bg-surface); }
</style>
