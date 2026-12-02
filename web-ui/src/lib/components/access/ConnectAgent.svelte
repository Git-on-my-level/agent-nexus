<script>
  import SetupPrompt from "$lib/components/setup/SetupPrompt.svelte";
  import HostEnrollmentTokens from "$lib/components/access/HostEnrollmentTokens.svelte";

  let {
    cliBaseUrl,
    cliInstallCommand,
    workspaceLabel,
    workspaceHref = (path) => path,
    waiting = false,
    tokens = null,
    tokenError = "",
    now = Date.now(),
    oncreate = async () => {},
    onrevoke = async () => {},
  } = $props();
</script>

<div
  class="space-y-4 rounded-md border border-line bg-bg-soft px-4 py-3"
  data-host-enroll-help
>
  <SetupPrompt
    {cliBaseUrl}
    {cliInstallCommand}
    {workspaceLabel}
    heading="Connect an agent"
    lede="Enroll the computer where your agent runs. When the agent first uses anx, it appears under Agents in Access, where you can give it permissions."
  >
    {#snippet status()}
      {#if waiting}
        <p
          class="border-t border-line-subtle pt-3 text-micro text-fg-muted"
          data-host-waiting
        >
          Waiting for a computer to check in.
        </p>
      {/if}
      <a class="ui-prose-link text-micro" href={workspaceHref("/access#hosts")}
        >Review enrollment and permissions in Access</a
      >
    {/snippet}
  </SetupPrompt>
  {#if tokens !== null}
    <div class="space-y-2 border-t border-line-subtle pt-3">
      <p class="text-micro text-fg-muted">
        Create a one-time token for a machine that cannot wait for approval.
      </p>
      {#if tokenError}<p class="text-micro text-danger-text">
          {tokenError}
        </p>{/if}
      <HostEnrollmentTokens {tokens} {cliBaseUrl} {now} {oncreate} {onrevoke} />
    </div>
  {/if}
</div>
