<script>
  import AccessRequestRow from "$lib/components/access/AccessRequestRow.svelte";
  import HostEnrollmentRequest from "$lib/components/access/HostEnrollmentRequest.svelte";

  /**
   * Everything waiting on a decision, above everything already settled.
   * Agents asking for permissions come first: a person decides those, and an
   * enrolling machine is still polling. `#host-requests` is the anchor the
   * CLI's verification URL and the agent pages link to, so it stays here.
   */
  let {
    requests = [],
    enrollments = [],
    count = 0,
    now = Date.now(),
    requestName = () => "",
    requestHost = () => "",
    requestBusy = {},
    requestErrors = {},
    enrollmentBusy = {},
    enrollmentErrors = {},
    enrollmentsForbidden = false,
    requestsHidden = false,
    enrollmentsError = "",
    requestsError = "",
    ondecide = () => {},
    onenrollment = () => {},
  } = $props();
</script>

{#if requests.length || enrollments.length}
  <section
    id="host-requests"
    class="scroll-mt-20"
    aria-labelledby="pending-access-title"
    data-pending-access
  >
    <h2
      id="pending-access-title"
      class="mb-2 flex items-center gap-2 text-meta font-semibold text-fg"
    >
      <span
        class="h-2 w-2 rounded-full {count ? 'bg-warn' : 'bg-fg-subtle'}"
        aria-hidden="true"
      ></span>
      <!-- An approved ceremony is waiting on its machine, not on the
           reader, so a section holding only those does not claim to
           need a decision and the badge stays dark. -->
      {count ? "Waiting for you" : "Enrollment in progress"}
      {#if count}
        <span
          class="rounded-full bg-warn-soft px-1.5 text-micro font-semibold tabular-nums text-warn-text"
          data-pending-access-count>{count}</span
        >
      {/if}
    </h2>
    <ul class="pending-list divide-y divide-line-subtle">
      {#each requests as request (request.id)}
        <AccessRequestRow
          {request}
          {now}
          name={requestName(request)}
          hostSlug={requestHost(request)}
          busy={requestBusy[request.id] ?? ""}
          error={requestErrors[request.id] ?? ""}
          onapprove={(entry) => ondecide(entry, "approve")}
          ondeny={(entry, why) => ondecide(entry, "deny", why)}
        />
      {/each}
      {#each enrollments as enrollment (enrollment.id)}
        <HostEnrollmentRequest
          {enrollment}
          {now}
          busy={enrollmentBusy[enrollment.id] ?? ""}
          error={enrollmentErrors[enrollment.id] ?? ""}
          onapprove={(entry) => onenrollment(entry, "approve")}
          ondeny={(entry) => onenrollment(entry, "deny")}
        />
      {/each}
    </ul>
  </section>
{:else if enrollmentsForbidden}
  <p class="text-meta text-fg-muted" data-pending-access-forbidden>
    Only workspace administrators can see access requests.
  </p>
{/if}
<!-- Deciding a grant is human-only, so an agent administrator can read
     enrollments and not requests. Saying "ask for administration" there
     would be advice that cannot work. -->
{#if requestsHidden}
  <p class="text-micro text-fg-muted" data-access-requests-forbidden>
    Agents asking for a grant are shown to people only.
  </p>
{/if}
<!-- A read that failed says so. An empty section that quietly dropped
     one of its two sources would read as "nothing is waiting". -->
{#if enrollmentsError}
  <p class="rounded-md bg-danger-soft px-3 py-2 text-micro text-danger-text">
    Pending host requests did not load: {enrollmentsError}
  </p>
{/if}
{#if requestsError}
  <p
    class="rounded-md bg-danger-soft px-3 py-2 text-micro text-danger-text"
    data-access-requests-error
  >
    Access requests did not load: {requestsError}
  </p>
{/if}

<style>
  .pending-list {
    overflow: hidden;
    border-radius: var(--radius-md);
    background: var(--bg-soft);
    box-shadow:
      inset 0 0 0 1px color-mix(in srgb, var(--warn) 32%, var(--line)),
      0 0 0 3px color-mix(in srgb, var(--warn) 5%, transparent);
  }
</style>
