import { isSyntheticAnxHandle } from "$lib/actorSession";
import { initialsOf } from "$lib/avatarModel.js";
import { initialsFor } from "$lib/extensions/accountSession.js";

/** Machine-minted handles (`external.<hash>`, `passkey.<slug>.<hex>`) are not names. */
function isMachineHandle(username) {
  return isSyntheticAnxHandle(username) || /^external\./i.test(username);
}

/**
 * Build sidebar identity for the workspace shell: control plane shows account
 * profile (display name / email) while anx-core exposes a principal username
 * (often `external.*`). When both exist, prefer CP-friendly labels and show the
 * workspace handle as secondary copy only when a person chose it; a
 * machine-minted handle is never shown as a label.
 *
 * @param {{
 *   hostedMode: boolean,
 *   hostedAccount: { display_name?: string, email?: string } | null,
 *   selectedActorName: string,
 *   authenticatedAgent: { username?: string, actor_id?: string } | null,
 * }} input
 */
export function computeWorkspaceShellIdentity({
  hostedMode,
  hostedAccount,
  selectedActorName,
  authenticatedAgent,
}) {
  const username = String(authenticatedAgent?.username ?? "").trim();
  const coreDisplay = String(selectedActorName ?? "").trim();

  if (hostedMode && hostedAccount) {
    const displayName = String(hostedAccount.display_name ?? "").trim();
    const email = String(hostedAccount.email ?? "").trim();
    const cpPrimary = displayName || email;
    if (cpPrimary) {
      return {
        primaryLabel: cpPrimary,
        secondaryLabel:
          username && username !== cpPrimary && !isMachineHandle(username)
            ? username
            : "",
        initials: initialsFor(hostedAccount),
      };
    }
  }

  // A machine-minted handle (`external.4f…`) is never a label: before the
  // account profile loads it would read as initials like "E4".
  const named = [coreDisplay, username].find(
    (label) => label && !isMachineHandle(label),
  );
  const primary =
    named || (coreDisplay || username ? "You" : "Unknown identity");
  return {
    primaryLabel: primary,
    secondaryLabel: "",
    initials: initialsOf(primary),
  };
}
