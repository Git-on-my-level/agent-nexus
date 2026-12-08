import { isSyntheticAnxHandle } from "$lib/actorSession";
import { initialsOf } from "$lib/avatarModel.js";
import { initialsFor } from "$lib/extensions/accountSession.js";

/** Machine-minted handles (`external.<hash>`, `passkey.<slug>.<hex>`) are not names. */
function isMachineHandle(username) {
  return isSyntheticAnxHandle(username) || /^external\./i.test(username);
}

/**
 * Words the UI puts in place of a name it does not have ("External user"
 * for an `external.*` principal). They read as somebody else's identity in
 * the account row, so they are never a label either.
 */
const PLACEHOLDER_NAMES = /^(external user|workspace member|unknown actor)$/i;

/**
 * Build sidebar identity for the workspace shell: control plane shows account
 * profile (display name / email) while anx-core exposes a principal username
 * (often `external.*`). When both exist, prefer CP-friendly labels and show the
 * workspace handle as secondary copy only when a person chose it; a
 * machine-minted handle is never shown as a label.
 *
 * @param {{
 *   hostedMode: boolean,
 *   hostedAccount?: { display_name?: string, email?: string } | null,
 *   hostedSession?: { phase?: string, account?: object | null } | null,
 *   selectedActorName: string,
 *   authenticatedAgent: { username?: string, actor_id?: string } | null,
 * }} input
 */
export function computeWorkspaceShellIdentity({
  hostedMode,
  hostedAccount = null,
  hostedSession = null,
  selectedActorName,
  authenticatedAgent,
}) {
  const account = hostedAccount ?? hostedSession?.account ?? null;
  const username = String(authenticatedAgent?.username ?? "").trim();
  const coreDisplay = String(selectedActorName ?? "").trim();

  if (hostedMode && account) {
    const displayName = String(account.display_name ?? "").trim();
    const email = String(account.email ?? "").trim();
    const cpPrimary = displayName || email;
    if (cpPrimary) {
      return {
        primaryLabel: cpPrimary,
        secondaryLabel:
          username && username !== cpPrimary && !isMachineHandle(username)
            ? username
            : "",
        initials: initialsFor(account),
      };
    }
  }

  // While the hosted account is still loading, stay quiet: an empty label
  // the rail draws as a placeholder, never a guess that flips to the real
  // name a moment later ("EU External user" → "DZ David Zhang").
  const phase = String(hostedSession?.phase ?? "");
  if (hostedMode && !account && (phase === "idle" || phase === "loading"))
    return {
      primaryLabel: "",
      secondaryLabel: "",
      initials: "",
      pending: true,
    };

  // A machine-minted handle (`external.4f…`) is never a label: before the
  // account profile loads it would read as initials like "E4".
  const named = [coreDisplay, username].find(
    (label) =>
      label && !isMachineHandle(label) && !PLACEHOLDER_NAMES.test(label),
  );
  const primary =
    named || (coreDisplay || username ? "You" : "Unknown identity");
  return {
    primaryLabel: primary,
    secondaryLabel: "",
    initials: initialsOf(primary),
  };
}
