/**
 * Pure rules for the images an ask carries (`entry.attachments[]`).
 */
const text = (v) => String(v ?? "").trim();
const ROLES = { before: "Before", after: "After", screen: "" };

/**
 * @returns {{ id: string, caption: string, role: string, badge: string,
 *   url: string, alt: string }[]}
 */
export function askImages(entry) {
  const list = Array.isArray(entry?.attachments) ? entry.attachments : [];
  return list
    .filter((a) => text(a?.id))
    .map((a, i) => {
      const role = Object.hasOwn(ROLES, text(a.role)) ? text(a.role) : "";
      const badge = ROLES[role] ?? "";
      const caption = text(a.caption);
      const name = `Image ${i + 1} of ${list.length}`;
      return {
        id: text(a.id),
        caption,
        role,
        badge,
        url: text(a.url),
        alt: [badge, caption || name].filter(Boolean).join(": "),
      };
    });
}

/** Indexes of the first before and first after image, or null. */
export function comparePair(images) {
  const before = images.findIndex((i) => i.role === "before");
  const after = images.findIndex((i) => i.role === "after");
  return before >= 0 && after >= 0 ? { before, after } : null;
}
