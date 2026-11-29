import { browser } from "$app/environment";
import { coreClient } from "$lib/coreClient";
import {
  decisionKeys,
  fetchDecisionTotal,
  fetchMoreDecisions,
} from "$lib/decideDirect.js";

/** Open asks past the brief cap. The brief stays the first page. */
export class DecidePages {
  decisions = $state([]);
  total = $state(0);
  cursor = $state("");
  done = $state(false);
  loading = $state(false);
  error = $state(false);
  generation = "";

  reset(stamp) {
    this.generation = stamp;
    this.decisions = [];
    this.cursor = "";
    this.done = false;
    this.error = false;
    this.total = 0;
  }

  async sync(brief) {
    if (!browser || !brief) return;
    // generated_at changes on every refresh. The loaded pages stay until the
    // brief's own decision ids change, so a refresh does not hide them.
    const stamp = (brief.decisions ?? [])
      .flatMap((decision) => decisionKeys(decision))
      .sort()
      .join("\n");
    if (stamp !== this.generation) this.reset(stamp);
    if (!brief.truncated?.decisions) return;
    const wanted = this.generation;
    try {
      const total = await fetchDecisionTotal(coreClient);
      if (this.generation === wanted) this.total = total;
    } catch {
      // The count is a label. The loaded page is already on screen.
    }
  }

  more = async (shown) => {
    if (!browser || this.loading || this.done) return;
    this.loading = true;
    this.error = false;
    const wanted = this.generation;
    try {
      const page = await fetchMoreDecisions(coreClient, {
        cursor: this.cursor,
        shown,
      });
      if (this.generation !== wanted) return;
      this.decisions = [...this.decisions, ...page.decisions];
      this.cursor = page.cursor;
      this.done = page.done;
      if (page.total) this.total = page.total;
    } catch {
      if (this.generation === wanted) this.error = true;
    } finally {
      if (this.generation === wanted) this.loading = false;
    }
  };
}
