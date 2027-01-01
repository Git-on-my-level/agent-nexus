/**
 * Pure client-side sorting, filtering, and inline sparkline geometry for
 * `table` and `evidence-table` panels in `anx.visual-report`.
 */

const MISSING_TOKENS = new Set([
  "",
  "—",
  "–",
  "-",
  "n/a",
  "na",
  "none",
  "no data",
  "unknown",
  "unavailable",
]);

const SUFFIX_MULTIPLIERS = {
  k: 1e3,
  m: 1e6,
  b: 1e9,
  t: 1e12,
};

const BYTE_MULTIPLIERS = {
  b: 1,
  kb: 1e3,
  mb: 1e6,
  gb: 1e9,
  tb: 1e12,
  kib: 1024,
  mib: 1024 ** 2,
  gib: 1024 ** 3,
  tib: 1024 ** 4,
};

const SHORT_MONTHS = {
  jan: 0,
  feb: 1,
  mar: 2,
  apr: 3,
  may: 4,
  jun: 5,
  jul: 6,
  aug: 7,
  sep: 8,
  oct: 9,
  nov: 10,
  dec: 11,
};

/** Extract human-visible text from any table cell for filtering. */
export function cellSearchText(cell) {
  if (cell === null || cell === undefined) return "";
  if (typeof cell === "string") return cell;
  if (typeof cell === "number") return String(cell);
  if (typeof cell === "object" && !Array.isArray(cell)) {
    if (typeof cell.pill === "string") return cell.pill;
    if (typeof cell.meter === "number" && Number.isFinite(cell.meter)) {
      const pct = `${Math.round(Math.max(0, Math.min(100, cell.meter * 100)))}%`;
      return cell.label ? `${cell.label} ${pct}` : pct;
    }
    if (Array.isArray(cell.spark)) {
      return cell.label ? String(cell.label) : "";
    }
    if (typeof cell.link === "string" && typeof cell.label === "string") {
      return cell.label;
    }
  }
  return "";
}

/**
 * Smart-parse a table cell into a comparable sort key.
 * Missing values (`—`, `no data`, null, etc.) always return `{ missing: true }`
 * so they sort last in both ascending and descending orders.
 */
export function parseSortableValue(cell) {
  if (cell === null || cell === undefined) return { missing: true };
  if (typeof cell === "number") {
    return Number.isFinite(cell) ? { kind: "num", value: cell } : { missing: true };
  }
  if (typeof cell === "object" && !Array.isArray(cell)) {
    if (typeof cell.meter === "number" && Number.isFinite(cell.meter)) {
      return { kind: "num", value: cell.meter };
    }
    if (Array.isArray(cell.spark) && cell.spark.length > 0) {
      const last = cell.spark[cell.spark.length - 1];
      if (typeof last === "number" && Number.isFinite(last)) {
        return { kind: "num", value: last };
      }
      return { missing: true };
    }
    if (typeof cell.pill === "string") {
      return parseSortableValue(cell.pill);
    }
    if (typeof cell.link === "string" && typeof cell.label === "string") {
      return parseSortableValue(cell.label);
    }
    return { missing: true };
  }

  const raw = String(cell).trim();
  const lower = raw.toLowerCase();
  if (MISSING_TOKENS.has(lower)) return { missing: true };

  // Duration strings like "1h 20m", "2d 4h", "45s", "3m 10s" (lowercase units
  // only so compact counts like "450M" are not misread as 450 minutes).
  const durMatch = raw.match(
    /^(?:[<>≤≥~≈]\s*)?(?:(\d+(?:\.\d+)?)d)?\s*(?:(\d+(?:\.\d+)?)h)?\s*(?:(\d+(?:\.\d+)?)m(?!s))?\s*(?:(\d+(?:\.\d+)?)s)?\s*(?:(\d+(?:\.\d+)?)ms)?$/,
  );
  if (
    durMatch &&
    (durMatch[1] || durMatch[2] || durMatch[3] || durMatch[4] || durMatch[5])
  ) {
    const seconds =
      Number(durMatch[1] || 0) * 86400 +
      Number(durMatch[2] || 0) * 3600 +
      Number(durMatch[3] || 0) * 60 +
      Number(durMatch[4] || 0) +
      Number(durMatch[5] || 0) / 1000;
    return { kind: "num", value: seconds };
  }

  // Bytes strings like "14.2 GiB", "512 B", "4.5 MB".
  // Single-letter "b" requires a space so compact counts like "107.5B" parse as billions.
  const byteMatch = lower.match(
    /^(?:[<>≤≥~≈]\s*)?([+-]?\d[\d,]*(?:\.\d+)?)(?:\s*(kib|mib|gib|tib|kb|mb|gb|tb)|\s+(b))$/,
  );
  if (byteMatch) {
    const n = Number(byteMatch[1].replaceAll(",", ""));
    const unit = byteMatch[2] || byteMatch[3];
    const mult = BYTE_MULTIPLIERS[unit];
    if (Number.isFinite(n) && mult) return { kind: "num", value: n * mult };
  }

  // ISO dates: YYYY-MM-DD or YYYY-MM-DDTHH:MM...
  if (/^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)?$/.test(raw)) {
    const ms = Date.parse(raw);
    if (Number.isFinite(ms)) return { kind: "num", value: ms };
  }

  // Short dates like "Dec 31", "Dec 31, 2026", "Jan 2 14:30".
  const shortDate = lower.match(
    /^(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)\s+(\d{1,2})(?:,?\s+(\d{4}))?(?:\s+(\d{1,2}):(\d{2}))?$/,
  );
  if (shortDate) {
    const month = SHORT_MONTHS[shortDate[1]];
    const day = Number(shortDate[2]);
    const year = shortDate[3] ? Number(shortDate[3]) : 2000;
    const hour = shortDate[4] ? Number(shortDate[4]) : 0;
    const min = shortDate[5] ? Number(shortDate[5]) : 0;
    if (day >= 1 && day <= 31) {
      return { kind: "num", value: Date.UTC(year, month, day, hour, min) };
    }
  }

  // Numeric, currency ($14.8k, >=$6,231), compact counts (107.5B, 450M), percentages (96.9%).
  const normalized = raw.replace(/−/g, "-");
  const numMatch = normalized.match(
    /^(?:[<>≤≥~≈]=?\s*)?([+-])?\s*\$?\s*(\d[\d,]*(?:\.\d+)?|\.\d+)\s*([kKmMbBtT])?\s*(%)?$/,
  );
  if (numMatch) {
    const sign = numMatch[1] === "-" ? -1 : 1;
    const base = Number(numMatch[2].replaceAll(",", ""));
    const suffix = numMatch[3] ? SUFFIX_MULTIPLIERS[numMatch[3].toLowerCase()] : 1;
    if (Number.isFinite(base)) {
      return { kind: "num", value: sign * base * suffix };
    }
  }

  return { kind: "text", value: lower };
}

/**
 * Return sorted row entries (`{ cells, ... }`). Missing values always sort last.
 * When `direction` is `""`, returns a shallow copy in original order.
 */
export function sortTableRows(entries, colIndex, direction) {
  if (!direction || colIndex < 0) return entries;
  const factor = direction === "desc" ? -1 : 1;
  return entries
    .map((entry, idx) => ({
      entry,
      idx,
      key: parseSortableValue(entry.cells[colIndex]),
    }))
    .sort((a, b) => {
      if (a.key.missing && b.key.missing) return a.idx - b.idx;
      if (a.key.missing) return 1;
      if (b.key.missing) return -1;
      if (a.key.kind === "num" && b.key.kind === "num") {
        if (a.key.value !== b.key.value) {
          return (a.key.value - b.key.value) * factor;
        }
        return a.idx - b.idx;
      }
      if (a.key.kind !== b.key.kind) {
        return (a.key.kind === "num" ? -1 : 1) * factor;
      }
      const cmp = a.key.value.localeCompare(b.key.value);
      return cmp !== 0 ? cmp * factor : a.idx - b.idx;
    })
    .map((item) => item.entry);
}

/** Case-insensitive substring filter across visible cell text & entity key. */
export function filterTableRows(entries, query) {
  const q = String(query ?? "").trim().toLowerCase();
  if (!q) return entries;
  return entries.filter((entry) => {
    if (entry.entity && entry.entity.toLowerCase().includes(q)) return true;
    return entry.cells.some((cell) =>
      cellSearchText(cell).toLowerCase().includes(q),
    );
  });
}

/** Inline 60×18 SVG sparkline coordinates + end-dot for `{ spark: number[] }` cells. */
export function sparklineGeometry(values, width = 60, height = 18) {
  const padX = 2.5;
  const padY = 2.5;
  const innerW = width - padX * 2;
  const innerH = height - padY * 2;
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min;
  const pts = values.map((v, i) => {
    const x =
      values.length <= 1 ? padX : padX + (i / (values.length - 1)) * innerW;
    const y =
      range === 0 ? height / 2 : padY + innerH - ((v - min) / range) * innerH;
    return [Number(x.toFixed(1)), Number(y.toFixed(1))];
  });
  const last = pts[pts.length - 1];
  return {
    points: pts.map((p) => p.join(",")).join(" "),
    lastX: last[0],
    lastY: last[1],
  };
}
