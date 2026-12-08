// The HTTP contract version advertised by /version is independent of SQLite migrations.
export const EXPECTED_SCHEMA_VERSION = "0.6.0";

export function normalizeBaseUrl(value) {
  if (!value) {
    return "";
  }

  return String(value).trim().replace(/\/+$/, "");
}
