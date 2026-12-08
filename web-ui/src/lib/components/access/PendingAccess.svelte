<script>
  import AccessRequestRow from "$lib/components/access/AccessRequestRow.svelte";
  import HostEnrollmentRequest from "$lib/components/access/HostEnrollmentRequest.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";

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
    <div class="pg-section-head">
      <!-- An approved ceremony is waiting on its machine, not on the
           reader, so a section holding only those does not claim to
           need a decision and the badge stays dark. -->
      <h2 id="pending-access-title" class="pg-section-label">
        {count ? "Waiting for you" : "Enrollment in progress"}
      </h2>
      {#if count}
        <span class="pending-count" data-pending-access-count>{count}</span>
      {/if}
    </div>
    <ul class="pending-list">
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
  <p class="pg-section-quiet" data-pending-access-forbidden>
    Only workspace administrators can see access requests.
  </p>
{:else if !enrollmentsError && !requestsError && !requestsHidden}
  <EmptyState icon="done" text="Nothing is waiting on you." />
{/if}
<!-- Deciding a grant is human-only, so an agent administrator can read
     enrollments and not requests. Saying "ask for administration" there
     would be advice that cannot work. -->
{#if requestsHidden}
  <p class="mt-2 text-micro text-tertiary" data-access-requests-forbidden>
    Agents asking for a grant are shown to people only.
  </p>
{/if}
<!-- A read that failed says so. An empty section that quietly dropped
     one of its two sources would read as "nothing is waiting". -->
{#if enrollmentsError}
  <div class="mt-2">
    <Callout tone="danger"
      >Pending host requests did not load: {enrollmentsError}</Callout
    >
  </div>
{/if}
{#if requestsError}
  <div class="mt-2" data-access-requests-error>
    <Callout tone="danger"
      >Access requests did not load: {requestsError}</Callout
    >
  </div>
{/if}

<style>
  .pending-count {
    padding: 0 var(--space-6);
    border-radius: var(--radius-full);
    background: var(--status-warn-bg);
    color: var(--status-warn);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
    font-variant-numeric: tabular-nums;
  }
  .pending-list > :global(li + li) {
    border-top: 1px solid var(--border-subtle);
  }
</style>
