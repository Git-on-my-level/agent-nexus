const MAX_REF_LENGTH = 512;
const VALUE_RE = /^[A-Za-z0-9._~:@+=-]+$/;
export function isSafeRefValue(value) {
  const text = String(value ?? "");
  if (!text || text.length > MAX_REF_LENGTH) return false;
  // `.` and `..` survive encodeURIComponent and are dot segments.
  if (/^\.+$/.test(text)) return false;
  return VALUE_RE.test(text);
}
